package characters

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

// UseMiracleEquipment consumes a validated one-choice box. The regular
// booster grant cannot place an artifact or persist a bound-soul flag.
// The 100 ms cooldown, debit, instance and restrictions commit together.
func (s *Store) UseMiracleEquipment(ctx context.Context, role int64, slot uint16, box uint32, def catalog.Item) (Item, []BoosterGranted, error) {
	used := Item{Slot: slot, Template: box}
	lo, hi, ok := StackableSlotRange("[booster selection]")
	if role <= 0 || !ok || slot < lo || slot > hi || def.Stackable || def.ID == 0 {
		return used, nil, fmt.Errorf("invalid exploration selector")
	}
	switch box {
	case 490041686:
		ok = def.MinimumLevel == 115 && (def.Kind == "[amulet]" || def.Kind == "[wrist]" || def.Kind == "[ring]")
	case 490041700, 490041701, 490041702:
		ok = SupportedCreature(def.ID, def.Kind) && def.Kind == [3]string{"[artifact red]", "[artifact blue]", "[artifact green]"}[box-490041700]
	default:
		ok = false
	}
	if !ok {
		return used, nil, fmt.Errorf("unsupported exploration selection")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return used, nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS miracle_note_cooldown(role INTEGER,box INTEGER,ready INTEGER NOT NULL, PRIMARY KEY(role,box)) WITHOUT ROWID"); err != nil {
		return used, nil, err
	}
	now := time.Now()
	res, err := tx.ExecContext(ctx, "INSERT INTO miracle_note_cooldown VALUES(?,?,?) ON CONFLICT(role,box) DO UPDATE SET ready=excluded.ready WHERE ready<=?", role, box, now.Add(100*time.Millisecond).UnixNano(), now.UnixNano())
	if err != nil {
		return used, nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return used, nil, fmt.Errorf("exploration selector on cooldown")
	}
	if err = tx.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity>0", role, slot, box).Scan(&used.Quantity); err != nil {
		return used, nil, err
	}
	used.Quantity--
	q := "UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=?"
	if used.Quantity == 0 {
		q = "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?"
	}
	if _, err = tx.ExecContext(ctx, q, role, slot, box); err != nil {
		return used, nil, err
	}
	origin := fmt.Sprintf("miracle:%d:%d:%d", role, box, now.UnixNano())
	grant := BoosterGranted{Template: def.ID, Count: 1}
	if box == 490041686 {
		slots, err := usedBagSlots(ctx, tx, role)
		if err != nil {
			return used, nil, err
		}
		it, err := placeEquipment(ctx, tx, role, def.ID, def.Durability, origin, slots)
		if err != nil {
			return used, nil, err
		}
		// The same bound-soul bit CNDisjoint.Roll consumes on disassembly.
		var data [212]byte
		binary.LittleEndian.PutUint16(data[:], it.Slot)
		binary.LittleEndian.PutUint32(data[2:], it.Template)
		binary.LittleEndian.PutUint16(data[11:], it.Durability)
		data[123] = 0x80
		if _, err = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", it.ID, role, data[:], now.UTC().Format(time.RFC3339Nano)); err != nil {
			return used, nil, err
		}
		grant.Slot = it.Slot
	} else {
		if err = grantCreatureTx(ctx, tx, role, def.ID, def.Kind, def.Durability, origin); err != nil {
			return used, nil, err
		}
		if err = tx.QueryRowContext(ctx, "SELECT slot FROM items WHERE character_id=? AND origin=? AND space=?", role, origin, CreatureSpace).Scan(&grant.Slot); err != nil {
			return used, nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return used, nil, err
	}
	return used, []BoosterGranted{grant}, nil
}
