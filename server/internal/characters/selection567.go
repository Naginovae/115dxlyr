package characters

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

// UseSelection567 commits a validated one-item December choice and its
// original resale and disassembly flags in the same inventory transaction.
func (s *Store) UseSelection567(ctx context.Context, role int64, slot uint16, box uint32, def catalog.Item) (Item, []BoosterGranted, error) {
	var empty Item
	lo, hi, ok := StackableSlotRange("[booster selection]")
	if !ok || slot < lo || slot > hi || role <= 0 || def.ID == 0 || def.Stackable {
		return empty, nil, fmt.Errorf("invalid December selection")
	}
	switch box {
	case 490720121:
		ok = def.MinimumLevel == 100 && def.Kind != "[weapon]"
	case 490044487:
		ok = def.MinimumLevel == 100
	case 490043200, 490044728:
		ok = def.MinimumLevel == 115 && def.Kind != "[weapon]"
	case 490044738:
		ok = def.MinimumLevel == 115 && (def.Kind == "[ring]" || def.Kind == "[amulet]" || def.Kind == "[wrist]")
	default:
		ok = false
	}
	if !ok {
		return empty, nil, fmt.Errorf("unsupported December selection")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, nil, err
	}
	defer tx.Rollback()
	now := time.Now()
	if box == 490044738 {
		if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS selector_567_cooldown(role INTEGER PRIMARY KEY,ready INTEGER NOT NULL)"); err != nil {
			return empty, nil, err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO selector_567_cooldown VALUES(?,?) ON CONFLICT(role) DO UPDATE SET ready=excluded.ready WHERE ready<=?", role, now.Add(100*time.Millisecond).UnixNano(), now.UnixNano())
		if err != nil {
			return empty, nil, err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return empty, nil, fmt.Errorf("December selector on cooldown")
		}
	}
	// Both kinds occupy the same consumption bag. Validate the exact source
	// slot and debit only one copy, including in the last-stack case.
	used, err := consumeMedicine(ctx, tx, role, slot, box)
	if err != nil {
		return empty, nil, err
	}
	slots, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return empty, nil, err
	}
	it, err := placeEquipment(ctx, tx, role, def.ID, def.Durability, fmt.Sprintf("selector567:%d:%d:%d", role, box, now.UnixNano()), slots)
	if err != nil {
		return empty, nil, err
	}
	var state [212]byte
	binary.LittleEndian.PutUint16(state[:], it.Slot)
	binary.LittleEndian.PutUint32(state[2:], it.Template)
	binary.LittleEndian.PutUint16(state[11:], it.Durability)
	state[187] = 2
	if box != 490044487 && box != 490720121 {
		state[123] = 0x80
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", it.ID, role, state[:], now.UTC().Format(time.RFC3339Nano)); err != nil {
		return empty, nil, err
	}
	if err = tx.Commit(); err != nil {
		return empty, nil, err
	}
	return used, []BoosterGranted{{Template: it.Template, Slot: it.Slot, Count: 1}}, nil
}
