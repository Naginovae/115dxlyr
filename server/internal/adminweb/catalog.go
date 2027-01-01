package adminweb

import (
	"context"
	"database/sql"
	"dnflocal/internal/characters"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Item struct {
	ID                      uint32
	Name, Kind, Source, SHA string
	Stackable               bool
	StackLimit, Durability  uint32
	Expires, MailReason     string
	MaxCount                uint32
	CNMail                  bool
	Level                   int
	Rarity                  *int
	Jobs                    string
	Detail                  string
	CanGrow, CanAmplify     bool
}

func (v Item) attachment(count uint32) characters.MailAttachment {
	_, kindAvatar := characters.AvatarPartKind(v.Kind)
	avatar := !v.Stackable && kindAvatar
	space := byte(0)
	if avatar {
		space = 1
	}
	return characters.MailAttachment{Template: v.ID, Count: count, StackLimit: v.StackLimit, Kind: v.Kind, Equipment: !v.Stackable, Avatar: avatar, Space: space, Durability: uint16(v.Durability)}
}

const itemColumns = `SELECT i.id, i.name, i.kind, i.source, i.sha, i.stackable, i.stack_limit,
	i.durability, i.expires, i.mail_reason, `

// CN indexes add the item table alongside the original admin items table.
// Older indexes still work, with unknown level, rarity and job requirements.
func (s *Server) itemSelect(ctx context.Context) (string, bool, error) {
	var extended bool
	if err := s.Index.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='item')`).Scan(&extended); err != nil {
		return "", false, err
	}
	if !extended {
		return itemColumns + `-1, NULL, '' FROM items i`, false, nil
	}
	return itemColumns + `coalesce(d.level,-1), d.rarity, coalesce(d.jobs,'')
		FROM items i LEFT JOIN item d ON d.id=i.id`, true, nil
}

func (s *Server) readItem(row interface{ Scan(...any) error }) (Item, error) {
	var v Item
	if err := row.Scan(&v.ID, &v.Name, &v.Kind, &v.Source, &v.SHA, &v.Stackable, &v.StackLimit,
		&v.Durability, &v.Expires, &v.MailReason, &v.Level, &v.Rarity, &v.Jobs); err != nil {
		return Item{}, err
	}
	s.checkAttachment(&v)
	a := v.attachment(1)
	v.CNMail = s.CNMail && s.Direct && v.MailReason == "" && (!a.Avatar || s.AvatarEquipment != nil) && (characters.CNMail{Attachment: a}).Supported()
	v.Detail = partLabel(v)
	v.CanGrow = s.Direct && v.canGrow() && v.MailReason == ""
	v.CanAmplify = v.CanGrow && s.Amplification != nil && v.Rarity != nil && *v.Rarity >= 0 && *v.Rarity < len(s.Amplification.RarityNames)
	return v, nil
}

func (s *Server) item(ctx context.Context, id uint32) (Item, error) {
	query, _, err := s.itemSelect(ctx)
	if err != nil {
		return Item{}, err
	}
	v, err := s.readItem(s.Index.QueryRowContext(ctx, query+` WHERE i.id=?`, id))
	if err == sql.ErrNoRows {
		return Item{}, fmt.Errorf("物品目录中没有编号 %d", id)
	}
	return v, err
}

// Only these fixed predicates become part of SQL. User text and IDs are
// always parameters, so %, _ and [brackets] match literally.
var itemModes = map[string]string{
	"":           "1",
	"all":        "1",
	"mail":       "1",
	"equipment":  `i.stackable=0 AND i.kind IN ('[weapon]','[title name]','[coat]','[shoulder]','[pants]','[shoes]','[waist]','[amulet]','[wrist]','[ring]','[support]','[magic stone]','[earring]')`,
	"stackable":  "i.stackable=1",
	"consumable": `i.stackable=1 AND i.kind NOT IN ('[material]','[material expert job]','[quest]','[avatar emblem]','[flag gem]','[virtual]')`,
	"avatar":     `i.stackable=0 AND instr(i.kind,'avatar')>0`,
	"package":    `i.stackable=1 AND (instr(i.kind,'booster')>0 OR instr(i.kind,'package')>0 OR instr(i.kind,'box')>0 OR i.kind='[avatar gift]')`,
	"material":   `i.stackable=1 AND i.kind IN ('[material]','[material expert job]')`,
	"weapon":     `i.stackable=0 AND i.kind='[weapon]'`,
	"armor":      `i.stackable=0 AND i.kind IN ('[coat]','[shoulder]','[pants]','[shoes]','[waist]')`,
	"jewelry":    `i.stackable=0 AND i.kind IN ('[amulet]','[wrist]','[ring]')`,
	"special":    `i.stackable=0 AND i.kind IN ('[support]','[magic stone]','[earring]')`,
	"title":      `i.stackable=0 AND i.kind='[title name]'`,
	"pet":        `i.stackable=0 AND i.kind IN ('[creature]','[artifact red]','[artifact blue]','[artifact green]')`,
}

// Names are localized, but the underlying kind tags are English.
var itemKindNames = map[string]string{
	"武器": "weapon", "装备": "equipment", "称号": "title", "宠物": "pet",
	"材料": "material", "装扮": "avatar", "时装": "avatar", "消耗品": "consumable",
	"礼包": "package", "礼盒": "package",
	"防具": "armor", "首饰": "jewelry", "特殊装备": "special",
}

func (s *Server) search(ctx context.Context, r *http.Request) (any, error) {
	params := r.URL.Query()
	q := strings.TrimSpace(params.Get("q"))
	if utf8.RuneCountInString(q) > 120 {
		return nil, fmt.Errorf("搜索词最多 120 个字符")
	}
	after, err := strconv.ParseUint(params.Get("after"), 10, 32)
	if err != nil && params.Get("after") != "" {
		return nil, fmt.Errorf("无效的分页编号")
	}
	mode := params.Get("mode")
	predicate, ok := itemModes[mode]
	if !ok {
		return nil, fmt.Errorf("无效物品分类")
	}
	query, extended, err := s.itemSelect(ctx)
	if err != nil {
		return nil, err
	}
	suffix, extra, err := detailFilter(params, mode, extended)
	if err != nil {
		return nil, err
	}
	query += " WHERE i.id>? AND " + predicate + suffix
	args := append([]any{after}, extra...)
	if q != "" {
		if id, err := strconv.ParseUint(q, 10, 32); err == nil {
			query += " AND i.id=?"
			args = append(args, id)
		} else {
			query += " AND (instr(lower(i.name),?)>0 OR instr(lower(i.kind),?)>0"
			args = append(args, strings.ToLower(q), strings.ToLower(q))
			if alias, ok := itemKindNames[q]; ok {
				query += " OR (" + itemModes[alias] + ")"
			}
			for _, part := range itemParts {
				if part.matches(mode) && (part.Label == q || part.Key == "cross" && (q == "光杖" || q == "十字架")) {
					where, arg := part.condition()
					query += " OR (" + where + ")"
					args = append(args, arg)
				}
			}
			query += ")"
		}
	}
	for _, field := range []string{"level", "rarity"} {
		if raw := params.Get(field); raw != "" {
			n, err := strconv.ParseUint(raw, 10, 8)
			if err != nil || field == "level" && n > 115 || field == "rarity" && n > 10 {
				return nil, fmt.Errorf("无效的物品等级或稀有度")
			}
			if !extended {
				return nil, fmt.Errorf("当前物品目录没有等级及稀有度信息")
			}
			query += " AND d." + field + "=?"
			args = append(args, n)
		}
	}
	onlyMail := mode == "mail" || params.Get("mailable") == "1" || params.Get("mailable") == "true"
	cnMail := s.CNMail && s.Direct && params.Get("delivery") == "mail"
	if onlyMail && !s.PermanentItems {
		// Skip the unverified CN index cheaply when expiry checks are
		// enabled. readItem remains the final authority.
		query += " AND instr(i.mail_reason,'未校验邮件发放条件')=0"
	}
	rows, err := s.Index.QueryContext(ctx, query+" ORDER BY i.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// Page only the eligible results. Old mail_reason text is incomplete on
	// both indexes, so a LIMIT applied before checking would skip good rows.
	const pageSize = 50
	items := make([]Item, 0, pageSize)
	var next uint32
	more := false
	for rows.Next() {
		v, err := s.readItem(rows)
		if err != nil {
			return nil, err
		}
		if onlyMail && (v.MailReason != "" || cnMail && !v.CNMail) {
			continue
		}
		if len(items) == pageSize {
			more = true
			break
		}
		items = append(items, v)
		next = v.ID
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return map[string]any{"items": items, "more": more, "next": next}, nil
}
