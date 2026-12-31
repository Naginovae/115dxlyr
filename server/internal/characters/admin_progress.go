package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"dnflocal/internal/catalog"
)

const adminMaxLevel = 115

// The list and the mutation both check eligibility against a single snapshot.
// Never initialize a new character as a side effect of inspecting the roster.
func (s *Store) AdminProgressRoles(ctx context.Context, g *catalog.Gameplay) ([]AdminRole, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return adminReadRoles(ctx, tx, 0, g)
}

func adminReadRoles(ctx context.Context, tx *sql.Tx, role int64, g *catalog.Gameplay) ([]AdminRole, error) {
	// Both tables are created lazily on first entry. An empty save should
	// already be usable for the local GM dashboard.
	var hasInitial, hasSkills bool
	if err := tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='character_initial_state'),
		EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='learned_skills')`).Scan(&hasInitial, &hasSkills); err != nil {
		return nil, err
	}
	initial, skills := `'', ''`, `0, 0`
	var joins string
	if hasInitial {
		initial = `coalesce(i.source_sha256,''), coalesce(i.state_json,'')`
		joins += " LEFT JOIN character_initial_state i ON i.character_id=c.id"
	}
	var args []any
	if hasSkills && g != nil {
		skills = `coalesce(sk.spent,0), coalesce(sk.invalid,0)`
		joins += ` LEFT JOIN (
			SELECT character_id,sum(spent) AS spent,max(tree NOT IN (0,1) OR spent<0 OR source<>?) AS invalid
			FROM learned_skills GROUP BY character_id
		) sk ON sk.character_id=c.id`
		args = append(args, g.Source.Checksum)
	}
	query := `SELECT c.id,c.name,c.account,c.level,coalesce(w.gold,0),coalesce(a.balance,w.cera,0),
		CASE WHEN a.account IS NULL THEN '角色旧钱包' ELSE '账号共享钱包' END,
		c.profession,c.fatigue,c.fatigue_used,c.bonus_fatigue,coalesce(x.total,0),c.options,
		coalesce(t.source,''),coalesce(t.complete,0),` + initial + "," + skills + `
		FROM characters c LEFT JOIN wallets w ON w.character_id=c.id
		LEFT JOIN account_cera_v109 a ON a.account=c.account
		LEFT JOIN experience x ON x.character_id=c.id
		LEFT JOIN tutorial_progress t ON t.character_id=c.id` + joins + `
		WHERE c.account<>'' AND c.account NOT LIKE 'deleted:%' AND (?=0 OR c.id=?) ORDER BY c.id`
	rows, err := tx.QueryContext(ctx, query, append(args, role, role)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminRole{}
	for rows.Next() {
		var r AdminRole
		var options, raw []byte
		var source, tutorialSource string
		var spent int64
		var complete int
		var invalid bool
		if err := rows.Scan(&r.ID, &r.Name, &r.Account, &r.Level, &r.Gold, &r.Cera, &r.WalletMode,
			&r.Profession, &r.Fatigue, &r.FatigueUsed, &r.BonusFatigue, &r.XP, &options,
			&tutorialSource, &complete, &source, &raw, &spent, &invalid); err != nil {
			return nil, err
		}
		// characters.source_sha256 identifies character creation. The
		// authoritative gameplay source is stored in the initial state.
		var state InitialState
		switch {
		case g == nil || g.Source.Checksum == "":
			r.LevelHint = "未载入成长数据"
		case invalid:
			r.LevelHint = "技能数据与当前目录不匹配"
		default:
			total, err := g.LevelSP(r.Level)
			if err != nil || spent < 0 || spent > int64(total) {
				r.LevelHint = "技能点数据异常"
			} else {
				// Both skill trees draw from the same pool.
				r.TotalSP, r.SP = total, total-uint16(spent)
			}
		}
		if r.LevelHint == "" {
			switch {
			case CharacterMode(options) != CharacterModeOrdinary:
				r.LevelHint = "特殊模式角色使用独立的升级规则"
			case len(raw) == 0:
				r.LevelHint = "请先进入游戏完成教程"
			case json.Unmarshal(raw, &state) != nil || source != g.Source.Checksum || state.Source != source || state.Profession != r.Profession || (tutorialSource != "" && tutorialSource != source):
				r.LevelHint = "角色初始数据与当前目录不匹配"
			case state.BirthStage != "complete" || complete != 1 || tutorialSource != source:
				r.LevelHint = "请先完成新手教程"
			case r.Level >= adminMaxLevel:
				r.LevelHint = "已达到等级上限"
			case g.Level(r.XP) != r.Level:
				r.LevelHint = "当前等级与存档经验不一致"
			default:
				r.CanLevel = true
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminProgress applies exactly one operation. It never rewrites quest
// receipts, tutorial flags, learned skills, room charges or daily usage.
func (s *Store) AdminProgress(ctx context.Context, key string, role int64, action string, value uint32, g *catalog.Gameplay) (string, error) {
	if role <= 0 {
		return "", fmt.Errorf("无效角色")
	}
	switch action {
	case "level":
		if value < 2 || value > adminMaxLevel {
			return "", fmt.Errorf("目标等级须在 2 至 %d 之间", adminMaxLevel)
		}
	case "fatigue":
		if value != 0 {
			return "", fmt.Errorf("恢复疲劳无需填写数值")
		}
	default:
		return "", fmt.Errorf("不支持的角色操作")
	}
	raw, _ := json.Marshal(struct {
		Role   int64
		Action string
		Value  uint32
	}{role, action, value})
	payload := string(raw)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if prior, ok, err := adminReplay(ctx, tx, key, "progress", payload); err != nil || ok {
		return prior, err
	}
	rows, err := adminReadRoles(ctx, tx, role, g)
	if err != nil {
		return "", err
	}
	if len(rows) != 1 {
		return "", fmt.Errorf("角色不存在或已删除")
	}
	r := rows[0]
	record := map[string]any{"role": role, "action": action}
	switch action {
	case "level":
		if !r.CanLevel {
			return "", fmt.Errorf("%s", r.LevelHint)
		}
		target := byte(value)
		if target <= r.Level {
			return "", fmt.Errorf("目标等级须高于当前等级 %d", r.Level)
		}
		xp := g.ExperienceForLevel(target)
		if xp <= r.XP || g.Level(xp) != target {
			return "", fmt.Errorf("当前经验表缺少目标等级")
		}
		if _, err := g.LevelSP(target); err != nil {
			return "", fmt.Errorf("当前技能点表缺少目标等级")
		}
		total, applied, err := addExperienceTx(ctx, tx, role, "admin-level:"+key, xp-r.XP, g.Level)
		if err != nil {
			return "", err
		}
		if !applied || total != xp {
			return "", fmt.Errorf("经验变更与现有流水冲突")
		}
		record["before"], record["after"] = r.Level, target
		record["xp_before"], record["xp_after"] = r.XP, total
	case "fatigue":
		if r.FatigueUsed > r.Fatigue || r.Fatigue > 32767 {
			return "", fmt.Errorf("角色疲劳数据异常")
		}
		if r.FatigueUsed == 0 {
			return "", fmt.Errorf("角色疲劳值已满")
		}
		if _, err := tx.ExecContext(ctx, "UPDATE characters SET fatigue_used=0 WHERE id=?", role); err != nil {
			return "", err
		}
		record["before"], record["after"] = r.Fatigue-r.FatigueUsed, r.Fatigue
	}
	b, _ := json.Marshal(record)
	result := string(b)
	if err := adminRecord(ctx, tx, key, "progress", payload, result); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return result, nil
}
