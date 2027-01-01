package characters

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

// V5Gift contains only the inputs from the graduation list. All inventory
// properties, including the amplification value, come from the server catalog.
type V5Gift struct {
	Template uint32 `json:"item"`
	Count    uint32 `json:"count"`
	Amplify  bool   `json:"amp"`
}

const (
	v5Physical = 3
	v5Magical  = 4
	// Native N97 displays the first 100 pending envelopes. The persistent
	// queue has the same byte-sized count as SendAssetMail and AdminSendMail.
	v5QueueLimit = 255
)

func (a MailAttachment) hasGrowth() bool {
	return a.Reinforcement != 0 || a.AmplifyType != 0 || a.AmplifyLevel != 0 || a.AmplifyValue != 0
}

// CanGrow is shared by the item picker and direct/mail delivery paths.
func (a MailAttachment) CanGrow() bool {
	_, body := BodySlots[a.Kind]
	return body && a.Kind != "[title name]" && a.Equipment && !a.Avatar && a.Space == 0 && a.Count == 1
}

func (a MailAttachment) validGrowth() bool {
	if a.migrated {
		return a.Equipment && a.Count == 1 && (a.IsAvatarAttachment() || !a.Avatar && a.Space == 0) && binary.LittleEndian.Uint32(a.migratedState[2:6]) == a.Template && binary.LittleEndian.Uint16(a.migratedState[11:13]) == a.Durability
	}
	if !a.hasGrowth() {
		return true
	}
	if !a.CanGrow() {
		return false
	}
	if a.AmplifyType == 0 {
		return a.Reinforcement <= 31 && a.AmplifyLevel == 0 && a.AmplifyValue == 0
	}
	return a.Reinforcement == 0 && a.AmplifyLevel <= 31 && a.AmplifyType <= 4 && a.AmplifyValue > 0
}

// WithGrowth applies one shared 5-bit gear level. The nonzero attribute
// selects amplification instead of plain reinforcement. Keep the existing
// V5 mail field names so queued letters can still be claimed after updating.
func (a MailAttachment) WithGrowth(level, option byte, value uint16) (MailAttachment, error) {
	a.Reinforcement, a.AmplifyLevel = level, 0
	if option != 0 {
		a.Reinforcement, a.AmplifyLevel = 0, level
	}
	a.AmplifyType, a.AmplifyValue = option, value
	if !a.validGrowth() {
		return MailAttachment{}, fmt.Errorf("物品 %d 的强化或增幅设置无效", a.Template)
	}
	return a, nil
}

// EquipmentItem is shared by the N97 preview and both claim protocols.
// A zero enhancement level can still have a selected amplification attribute.
func (a MailAttachment) EquipmentItem(slot uint16) Item {
	it := Item{Slot: slot, Template: a.Template, Durability: a.Durability}
	if a.migrated {
		it.State = append([]byte(nil), a.migratedState[:]...)
		binary.LittleEndian.PutUint16(it.State, slot)
		return it
	}
	if a.hasGrowth() {
		it.State = make([]byte, 212)
		binary.LittleEndian.PutUint16(it.State, slot)
		binary.LittleEndian.PutUint32(it.State[2:], a.Template)
		it.State[10] = max(a.Reinforcement, a.AmplifyLevel)
		binary.LittleEndian.PutUint16(it.State[11:], a.Durability)
		it.State[19] = a.AmplifyType
		binary.LittleEndian.PutUint16(it.State[20:], a.AmplifyValue)
	}
	return it
}

func (s *Store) placeMailedEquipment(ctx context.Context, tx *sql.Tx, role int64, a MailAttachment, origin string, used map[uint32]bool) error {
	if a.IsAvatarAttachment() {
		_, e := placeMailedAvatar(ctx, tx, role, a, origin)
		return e
	}
	if s.OddInventoryEnabled() && a.Kind == "[odd]" {
		return s.placeMailedOdd(ctx, tx, role, a, origin)
	}
	it, err := placeEquipment(ctx, tx, role, a.Template, a.Durability, origin, used)
	if err != nil {
		return err
	}
	return a.saveGrowth(ctx, tx, role, it)
}

func (a MailAttachment) saveGrowth(ctx context.Context, tx *sql.Tx, role int64, it Item) error {
	if !a.hasGrowth() && !a.migrated {
		return nil
	}
	state := a.EquipmentItem(it.Slot).State
	_, err := tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", it.ID, role, state, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

// ResolveV5Gifts keeps one row per instance. Auras and creatures use their
// dedicated inventories because ordinary CN mail cannot represent them.
func ResolveV5Gifts(a *pvf.Archive, gifts []V5Gift, level byte, magic bool) ([]MailAttachment, error) {
	if a == nil || len(gifts) == 0 || len(gifts) > v5QueueLimit || level > 31 {
		return nil, fmt.Errorf("毕业礼清单或增幅等级无效")
	}
	amp, err := catalog.ImportAmplification(a)
	if err != nil {
		return nil, fmt.Errorf("读取增幅和物品脚本失败: %w", err)
	}
	avatarLookup, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		return nil, err
	}
	option := byte(v5Physical)
	if magic {
		option = v5Magical
	}
	out := make([]MailAttachment, 0, len(gifts))
	for _, g := range gifts {
		if g.Template <= 2 || g.Template == math.MaxUint32 || g.Count == 0 {
			return nil, fmt.Errorf("毕业礼物品 %d 或数量无效", g.Template)
		}
		_, equip := amp.EquipmentPaths[g.Template]
		att := MailAttachment{Template: g.Template, Equipment: equip, Count: 1}
		if equip {
			s, err := amp.EquipmentScript(g.Template)
			if err != nil {
				return nil, err
			}
			kind := catalog.SectionTokens(s, "[equipment type]")
			if len(kind) == 0 || kind[0].Type != 6 {
				return nil, fmt.Errorf("物品 %d 缺少装备类别", g.Template)
			}
			att.Kind = kind[0].Text
			if d := catalog.SectionTokens(s, "[durability]"); len(d) > 0 {
				if d[0].Type != 0 || d[0].Value < 0 || d[0].Value > math.MaxUint16 {
					return nil, fmt.Errorf("物品 %d 耐久度无效", g.Template)
				}
				att.Durability = uint16(d[0].Value)
			}
			if _, avatar := AvatarPartKind(att.Kind); avatar {
				att.Avatar, att.Space = true, 1
				item, ok := avatarLookup.Item(att.Template)
				if !ok {
					return nil, fmt.Errorf("missing avatar definition")
				}
				option, e := avatarLookup.DefaultAvatarOption(item)
				if e != nil {
					return nil, e
				}
				att.Durability = option
			} else if IsCreatureKind(att.Kind) {
				att.Space = CreatureSpace
			}
			if g.Amplify {
				rarity, _, err := amp.RequireAmplifiable(g.Template, option)
				if err != nil {
					return nil, fmt.Errorf("物品 %d 无法增幅: %w", g.Template, err)
				}
				value, err := amp.InitialValue(option, rarity)
				if err != nil {
					return nil, err
				}
				att.AmplifyLevel, att.AmplifyType, att.AmplifyValue = level, option, value
			}
		} else {
			if g.Amplify {
				return nil, fmt.Errorf("物品 %d 不是可增幅装备", g.Template)
			}
			s, err := amp.BookScript(g.Template)
			if err != nil {
				return nil, err
			}
			item, err := catalog.ProjectBoxItem(g.Template, s, true)
			if err != nil {
				return nil, fmt.Errorf("物品 %d 无法投递: %w", g.Template, err)
			}
			att.Kind, att.StackLimit = item.Kind, item.StackLimit
		}
		for remaining := g.Count; remaining > 0; remaining -= att.Count {
			if len(out) >= v5QueueLimit {
				return nil, fmt.Errorf("毕业礼份数超出收件箱容量")
			}
			if !att.Equipment {
				att.Count = min(remaining, catalog.EffectiveStackLimit(att.StackLimit))
			}
			if !validV5Attachment(att) {
				return nil, fmt.Errorf("物品 %d 类别 %s 暂不支持毕业发放", g.Template, att.Kind)
			}
			out = append(out, att)
		}
	}
	return out, nil
}

func validV5Attachment(a MailAttachment) bool {
	if a.Template <= 2 || a.Template == math.MaxUint32 || a.Kind == "" || a.Slot != 0 || a.Price != 0 || !a.validGrowth() {
		return false
	}
	if a.Avatar || a.IsAvatarAttachment() {
		return a.IsAvatarAttachment() && a.Count == 1 && !a.hasGrowth()
	}
	if IsCreatureKind(a.Kind) {
		return a.Equipment && a.Space == CreatureSpace && a.Count == 1 && a.StackLimit == 0 && !a.hasGrowth() && SupportedCreature(a.Template, a.Kind)
	}
	if a.Equipment {
		if _, body := BodySlots[a.Kind]; !body && a.Kind != "[primer]" && a.Kind != "[oath]" {
			return false
		}
	} else {
		switch a.Kind {
		case "[booster selection]", "[booster]", "[enchant waste]", "[material expert job]", "[material]", "[avatar emblem]", "[etc]":
		default:
			return false
		}
	}
	return (CNMail{Attachment: a}).Supported()
}

// SendV5Mail retains the envelope count expected by existing callers.
func (s *Store) SendV5Mail(ctx context.Context, role int64, batch string, attachments []MailAttachment) (int, error) {
	d, err := s.DeliverV5Gifts(ctx, role, batch, attachments)
	return d.Mail, err
}

type V5Delivery struct {
	Mail, Auras, Pets, Artifacts int
}

// DeliverV5Gifts requires OpenGameplay, OpenMail and OpenAdmin. The receipt,
// all direct grants and the mail escrows commit together. Replays return
// zero counts even if the client has already claimed the previous batch.
func (s *Store) DeliverV5Gifts(ctx context.Context, role int64, batch string, attachments []MailAttachment) (V5Delivery, error) {
	if role <= 0 || strings.TrimSpace(batch) == "" || len(batch) > 90 || len(attachments) == 0 || len(attachments) > v5QueueLimit {
		return V5Delivery{}, fmt.Errorf("无效毕业礼批次")
	}
	var d V5Delivery
	for _, a := range attachments {
		if !validV5Attachment(a) {
			return V5Delivery{}, fmt.Errorf("无效毕业礼附件 %d", a.Template)
		}
		switch {
		case a.IsAvatarAttachment():
			d.Auras++
		case a.Kind == "[creature]":
			d.Pets++
		case a.Space == CreatureSpace:
			d.Artifacts++
		default:
			d.Mail++
		}
	}
	payload, err := json.Marshal(struct {
		Role  int64
		Items []MailAttachment
	}{role, attachments})
	if err != nil {
		return V5Delivery{}, err
	}
	key := fmt.Sprintf("v5:graduation:%d:%s", role, batch)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return V5Delivery{}, err
	}
	defer tx.Rollback()
	if _, replay, err := adminReplay(ctx, tx, key, "v5_mail", string(payload)); err != nil || replay {
		return V5Delivery{}, err
	}
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return V5Delivery{}, err
	}
	if account != "local-stage1" {
		return V5Delivery{}, ErrCNMailUnavailable
	}
	if d.Mail > 0 {
		var pending int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM mail_text_v106 WHERE recipient_id=? AND state<>0", role).Scan(&pending); err != nil {
			return V5Delivery{}, err
		}
		if pending+d.Mail > v5QueueLimit {
			return V5Delivery{}, fmt.Errorf("请先清理邮箱，需 %d 封空间，剩余 %d 封: %w", d.Mail, v5QueueLimit-pending, ErrCNMailCapacity)
		}
	}
	now := time.Now().Unix()
	for i, a := range attachments {
		origin := fmt.Sprintf("%s:%d", key, i)
		if a.Space == CreatureSpace {
			if err = grantCreatureTx(ctx, tx, role, a.Template, a.Kind, a.Durability, origin); err != nil {
				return V5Delivery{}, fmt.Errorf("宠物栏无法收取物品 %d: %w", a.Template, err)
			}
			continue
		}
		if a.IsAvatarAttachment() {
			if _, err = placeMailedAvatar(ctx, tx, role, a, origin); err != nil {
				return V5Delivery{}, fmt.Errorf("光环无法放入装扮栏: %w", err)
			}
			continue
		}
		raw, err := json.Marshal(MailAssets{Items: []MailAttachment{a}})
		if err != nil {
			return V5Delivery{}, err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(?,?,?,?,?,1,?)", role, role, "毕业礼", "毕业道具，请查收。", now, origin)
		if err != nil {
			return V5Delivery{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return V5Delivery{}, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", id, string(raw)); err != nil {
			return V5Delivery{}, err
		}
	}
	result := fmt.Sprintf(`{"role":%d,"mail":%d,"avatar":%d,"pets":%d,"artifacts":%d}`, role, d.Mail, d.Auras, d.Pets, d.Artifacts)
	if err = adminRecord(ctx, tx, key, "v5_mail", string(payload), result); err != nil {
		return V5Delivery{}, err
	}
	if err = tx.Commit(); err != nil {
		return V5Delivery{}, err
	}
	return d, nil
}
