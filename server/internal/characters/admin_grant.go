package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// AdminGift is resolved from the local index. The browser supplies only
// template, count, level and attribute. The catalog determines AmplifyValue.
type AdminGift struct {
	Template, Count   uint32
	Name, Kind        string
	Stackable, Avatar bool
	StackLimit        uint32
	Durability        uint16
	Reinforcement     byte
	AmplifyType       byte   `json:",omitempty"`
	AmplifyValue      uint16 `json:",omitempty"`
}

func (s *Store) AdminGrant(ctx context.Context, key string, role int64, gifts []AdminGift) (string, error) {
	if role <= 0 || len(gifts) < 1 || len(gifts) > 16 {
		return "", fmt.Errorf("一次请选择 1 至 16 种物品")
	}
	payloadBytes, err := json.Marshal(struct {
		Role  int64
		Items []AdminGift
	}{role, gifts})
	if err != nil {
		return "", err
	}
	payload := string(payloadBytes)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if v, ok, err := adminReplay(ctx, tx, key, "grant", payload); err != nil || ok {
		return v, err
	}
	if _, err = accountForCera(ctx, tx, role); err != nil {
		return "", err
	}
	var ready int
	if err = tx.QueryRowContext(ctx, "SELECT 1 FROM character_initial_state WHERE character_id=?", role).Scan(&ready); err == sql.ErrNoRows {
		return "", fmt.Errorf("请先用该角色进入游戏一次")
	} else if err != nil {
		return "", err
	}
	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return "", err
	}
	seen := map[uint32]bool{}
	type receipt struct {
		Template      uint32
		Name          string
		Count         uint32
		Reinforcement byte
		AmplifyType   byte   `json:",omitempty"`
		AmplifyValue  uint16 `json:",omitempty"`
		Space         byte
		Slots         []uint16
	}
	entries := make([]receipt, 0, len(gifts))
	for _, v := range gifts {
		if v.Template == 0 || v.Template == 2 || seen[v.Template] || v.Count == 0 {
			return "", fmt.Errorf("物品 %d 重复或参数无效", v.Template)
		}
		// A batch can contain several copies of a template. Apply one
		// validated growth record per newly allocated equipment instance.
		gear, err := (MailAttachment{
			Template: v.Template, Kind: v.Kind, Count: 1, Equipment: !v.Stackable,
			Avatar: v.Avatar, Durability: v.Durability,
		}).WithGrowth(v.Reinforcement, v.AmplifyType, v.AmplifyValue)
		if err != nil {
			return "", err
		}
		if _, exact := AvatarPartKind(v.Kind); v.Avatar != exact || v.Stackable && exact {
			return "", fmt.Errorf("invalid GM avatar kind")
		}
		seen[v.Template] = true
		entry := receipt{Template: v.Template, Name: v.Name, Count: v.Count, Reinforcement: v.Reinforcement, AmplifyType: v.AmplifyType, AmplifyValue: v.AmplifyValue}
		if IsCreatureKind(v.Kind) {
			if v.Count > 56 || v.Reinforcement != 0 || v.Avatar || v.Stackable || !SupportedCreature(v.Template, v.Kind) {
				return "", fmt.Errorf("宠物或宠物装备 %d 不支持此发放参数", v.Template)
			}
			for i := uint32(0); i < v.Count; i++ {
				origin := fmt.Sprintf("gm:%s:%d:%d", key, v.Template, i)
				if err = grantCreatureTx(ctx, tx, role, v.Template, v.Kind, v.Durability, origin); err != nil {
					return "", fmt.Errorf("物品 %d 无法放入宠物栏 (%w)", v.Template, err)
				}
				var slot uint16
				if err = tx.QueryRowContext(ctx, "SELECT slot FROM items WHERE character_id=? AND space=7 AND origin=?", role, origin).Scan(&slot); err != nil {
					return "", err
				}
				entry.Slots = append(entry.Slots, slot)
			}
			entry.Space = 7
			entries = append(entries, entry)
			continue
		}
		if v.Stackable {
			lo, hi, ok := StackableSlotRange(v.Kind)
			if !ok || v.Avatar {
				return "", fmt.Errorf("物品 %d 没有匹配的背包栏位", v.Template)
			}
			item, err := placeStackable(ctx, tx, role, v.Template, v.Count, v.StackLimit, lo, hi, used)
			if err != nil {
				return "", fmt.Errorf("物品 %d 无法入包，请检查背包空位和堆叠上限 (%w)", v.Template, err)
			}
			entry.Slots = []uint16{item.Slot}
		} else {
			if v.Count > 100 || (!v.Avatar && v.Count > 56) {
				return "", fmt.Errorf("装备数量超出上限")
			}
			for i := uint32(0); i < v.Count; i++ {
				origin := fmt.Sprintf("gm:%s:%d:%d", key, v.Template, i)
				var item Item
				if v.Avatar {
					item, err = placeMailedAvatar(ctx, tx, role, gear, origin)
				} else {
					item, err = placeEquipment(ctx, tx, role, v.Template, v.Durability, origin, used)
				}
				if err != nil {
					return "", fmt.Errorf("物品 %d 无法入包，请检查空位 (%w)", v.Template, err)
				}
				if err = gear.saveGrowth(ctx, tx, role, item); err != nil {
					return "", err
				}
				entry.Space = item.Space
				entry.Slots = append(entry.Slots, item.Slot)
			}
		}
		entries = append(entries, entry)
	}
	raw, err := json.Marshal(map[string]any{"role": role, "items": entries})
	if err != nil {
		return "", err
	}
	result := string(raw)
	if err = adminRecord(ctx, tx, key, "grant", payload, result); err != nil {
		return "", err
	}
	return result, tx.Commit()
}

// AdminSnapshot uses SQLite's own consistent view, including committed WAL
// pages. Copying only characters.sqlite while a game is running loses changes.
func (s *Store) AdminSnapshot(ctx context.Context, file string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", file)
	return err
}

func (s *Store) HasAdminHistory(ctx context.Context) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='admin_operations_v114')").Scan(&exists)
	return exists, err
}
