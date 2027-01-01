package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"time"
)

// Base relics are a permanent 1-count floor once unlocked. Do not reset
// earned stock, and never replenish ordinary or ascended armor.
func ensureHolyTx(ctx context.Context, tx *sql.Tx, role int64, set uint32, base map[uint32]uint32) error {
	if set < 16201 || set > 16212 || len(base) != 132 {
		return fmt.Errorf("incomplete holy armory rules")
	}
	if _, err := tx.ExecContext(ctx, "UPDATE character_armory_state SET holy_part_set=? WHERE character_id=? AND holy_part_set<>?", set, role, set); err != nil {
		return err
	}
	stock, err := armoryStockTx(ctx, tx, role)
	if err != nil {
		return err
	}
	have := make(map[uint32]uint32, len(stock))
	for _, r := range stock {
		have[r.Template] = r.Count
	}
	var missing []ArmoryCredit
	for id := range base {
		if have[id] == 0 {
			missing = append(missing, ArmoryCredit{Template: id, Count: 1, Maximum: 1})
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return applyArmoryCredits(ctx, tx, role, missing)
}

func armoryEquipment(ctx context.Context, tx *sql.Tx, role int64) ([]Item, error) {
	rows, err := tx.QueryContext(ctx, `SELECT i.id,i.space,i.slot,i.template,i.durability,g.state FROM items i
 LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id
 WHERE i.character_id=? AND i.space IN (0,3)`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Item
	for rows.Next() {
		var it Item
		if err = rows.Scan(&it.ID, &it.Space, &it.Slot, &it.Template, &it.Durability, &it.State); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

type ArmoryReplacement struct {
	Source                 Item
	Target, Stock, Maximum uint32
	State                  [212]byte
}

type ArmoryChange struct {
	HolySet           uint32
	FirstHolyPhysical bool
	Replacements      []ArmoryReplacement
	Creations         []ArmoryCreation
	Gold              uint32
	Materials         []DungeonEntryCost
}

// ChangeArmoryOnce validates the current equipment under the same write
// lock as the payment, journal, growth bytes and replay receipt.
func (s *Store) ChangeArmoryOnce(ctx context.Context, role int64, key string, request []byte, initial []ArmoryCredit, base map[uint32]uint32,
	plan func([]Item, map[uint32]uint32, uint32) (ArmoryChange, error)) error {
	if key == "" || plan == nil || role <= 0 {
		return fmt.Errorf("missing armory identity")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	hash := sha256.Sum256(request)
	res, err := tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at)
 VALUES(?,?,?,x'01',?) ON CONFLICT(character_id,operation_key) DO NOTHING`, role, key, hash[:], now)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		var saved []byte
		if err = tx.QueryRowContext(ctx, "SELECT request_hash FROM item_use_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&saved); err != nil {
			return err
		}
		if !bytes.Equal(saved, hash[:]) {
			return fmt.Errorf("conflicting armory request")
		}
		return nil
	}
	holy, err := initArmoryTx(ctx, tx, role, initial)
	if err != nil {
		return err
	}
	stock, err := armoryStockTx(ctx, tx, role)
	if err != nil {
		return err
	}
	have := make(map[uint32]uint32, len(stock))
	for _, s := range stock {
		have[s.Template] = s.Count
	}
	equipment, err := armoryEquipment(ctx, tx, role)
	if err != nil {
		return err
	}
	change, err := plan(equipment, have, holy)
	if err != nil {
		return err
	}
	if change.FirstHolyPhysical && (holy != 0 || change.HolySet == 0 || len(change.Replacements) < 5 || len(change.Replacements) > 11 || change.Gold != 0 || len(change.Materials) != 0 || len(change.Creations) != 0) {
		return fmt.Errorf("invalid first holy physical plan")
	}
	if change.HolySet != 0 {
		holy = change.HolySet
	}
	if change.Gold > 0 {
		if err = armoryUpdate(ctx, tx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", change.Gold, role, change.Gold); err != nil {
			return fmt.Errorf("装备变换金币不足: %w", err)
		}
	}
	if len(change.Materials) > 0 {
		if _, err = planDungeonMaterials(ctx, tx, role, change.Materials, true); err != nil {
			return err
		}
	}
	if len(change.Creations) > 0 {
		if err = applyArmoryCreation(ctx, tx, role, key, now, change, base); err != nil {
			return err
		}
	}
	for _, r := range change.Replacements {
		it := r.Source
		if it.ID <= 0 || r.Target == 0 || r.Target == it.Template || binary.LittleEndian.Uint32(r.State[2:]) != r.Target || binary.LittleEndian.Uint16(r.State[:]) != it.Slot {
			return fmt.Errorf("invalid armory replacement")
		}
		// One permanent copy of each base relic is available to equip. Cycling
		// between sets must not mint a second permanent copy each time.
		if base[r.Target] != 0 {
			if holy == 0 || base[r.Target] != holy || r.Stock != r.Target {
				return fmt.Errorf("unavailable holy set")
			}
		} else {
			if r.Stock == 0 || base[r.Stock] != 0 {
				return fmt.Errorf("invalid armory debit")
			}
			if err = armoryUpdate(ctx, tx, "UPDATE character_armory_item SET quantity=quantity-1 WHERE character_id=? AND item_id=? AND quantity>0", role, r.Stock); err != nil {
				return err
			}
		}
		if change.FirstHolyPhysical {
			if base[r.Target] != holy || base[it.Template] != 0 || it.Space != 3 {
				return fmt.Errorf("invalid first holy replacement")
			}
		} else if base[it.Template] == 0 {
			if err = armoryUpdate(ctx, tx, `INSERT INTO character_armory_item(character_id,item_id,quantity) VALUES(?,?,1)
    ON CONFLICT(character_id,item_id) DO UPDATE SET quantity=quantity+1 WHERE quantity<?`, role, it.Template, r.Maximum); err != nil {
				return err
			}
		}
		if err = armoryUpdate(ctx, tx, "UPDATE items SET template=? WHERE id=? AND character_id=? AND space=? AND slot=? AND template=?", r.Target, it.ID, role, it.Space, it.Slot, it.Template); err != nil {
			return err
		}
		if err = armoryUpdate(ctx, tx, `INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)
    ON CONFLICT(item_id) DO UPDATE SET state=excluded.state,updated_at=excluded.updated_at WHERE item_growth.character_id=excluded.character_id`, it.ID, role, r.State[:], now); err != nil {
			return err
		}
	}
	if holy != 0 {
		if err = ensureHolyTx(ctx, tx, role, holy, base); err != nil {
			return err
		}
	}
	if _, err = armoryStockTx(ctx, tx, role); err != nil {
		return err
	}
	return tx.Commit()
}

func armoryUpdate(ctx context.Context, tx *sql.Tx, q string, args ...any) error {
	r, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("armory item unavailable, changed or full")
	}
	return nil
}
