package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"strings"
)

func knightPhysicalAddress567(i int) (byte, uint16) {
	if i == 0 {
		return 3, 24
	}
	return 33, uint16(i)
}
func knightShieldPhysical567(ctx context.Context, tx *sql.Tx, role int64, f *catalog.KnightShieldFeature567, before, after KnightShieldState567) error {
	if !f.Physical() {
		return nil
	}
	type row struct {
		id          int64
		space       byte
		slot        uint16
		template    uint32
		durability  uint16
		origin      string
		state       []byte
		random, pet bool
	}
	rows, e := tx.QueryContext(ctx, "SELECT i.id,i.space,i.slot,i.template,i.durability,i.origin,g.state,EXISTS(SELECT 1 FROM item_random_options WHERE item_id=i.id),EXISTS(SELECT 1 FROM item_creature WHERE item_id=i.id) FROM items i LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id WHERE i.character_id=? AND (i.space=33 OR i.space=3 AND i.slot=24)", role)
	if e != nil {
		return e
	}
	old := map[uint32]row{}
	for rows.Next() {
		var x row
		if e = rows.Scan(&x.id, &x.space, &x.slot, &x.template, &x.durability, &x.origin, &x.state, &x.random, &x.pet); e != nil {
			rows.Close()
			return e
		}
		p := int(x.slot)
		if x.space == 3 {
			p = 0
		}
		expectedSpace, expectedSlot := knightPhysicalAddress567(p)
		if p < 0 || p > 4 || x.space != expectedSpace || x.slot != expectedSlot || before[p] != x.template || x.durability != 0 || len(x.state) != 212 || binary.LittleEndian.Uint16(x.state) != x.slot || binary.LittleEndian.Uint32(x.state[2:]) != x.template || x.random || x.pet || !strings.HasPrefix(x.origin, fmt.Sprintf("knight-shield-native567:%d:", role)) {
			rows.Close()
			return fmt.Errorf("shield physical row conflict; preserved")
		}
		if _, ok := old[x.template]; ok {
			rows.Close()
			return fmt.Errorf("duplicate physical shield")
		}
		old[x.template] = x
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(old) > 0 {
		for _, id := range before {
			if id != 0 {
				if _, ok := old[id]; !ok {
					return fmt.Errorf("partial shield physical selection")
				}
			}
		}
	}
	// Avoid writing anything if rows already represent the same state.
	if before == after && len(old) > 0 {
		return nil
	}
	// Temporarily move known native pseudo objects outside their scoped addresses
	// to make swapping safe under the unique (role,space,slot) key.
	temp := 100
	for _, x := range old {
		temp++
		if _, e = tx.ExecContext(ctx, "UPDATE items SET space=33,slot=? WHERE id=? AND character_id=?", uint16(temp), x.id, role); e != nil {
			return e
		}
	}
	keep := map[uint32]bool{}
	for i, id := range after {
		if id == 0 {
			continue
		}
		def, ok := f.Items[id]
		if !ok {
			return fmt.Errorf("shield physical source missing")
		}
		keep[id] = true
		space, slot := knightPhysicalAddress567(i)
		x, exists := old[id]
		var itemID int64
		var raw []byte
		if exists {
			itemID = x.id
			raw = append([]byte(nil), x.state...)
			if _, e = tx.ExecContext(ctx, "UPDATE items SET space=?,slot=? WHERE id=? AND character_id=?", space, slot, itemID, role); e != nil {
				return e
			}
		} else {
			raw = make([]byte, 212)
			binary.LittleEndian.PutUint32(raw[2:], id)
			binary.LittleEndian.PutUint32(raw[6:], 46242)
			binary.LittleEndian.PutUint16(raw[11:], def.Durability)
			if e = tx.QueryRowContext(ctx, "INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,?,?,?,?,?) RETURNING id", role, space, slot, id, def.Durability, fmt.Sprintf("knight-shield-native567:%d:%d", role, id)).Scan(&itemID); e != nil {
				return e
			}
		}
		binary.LittleEndian.PutUint16(raw, slot)
		if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,CURRENT_TIMESTAMP) ON CONFLICT(item_id) DO UPDATE SET state=excluded.state,updated_at=excluded.updated_at", itemID, role, raw); e != nil {
			return e
		}
	}
	for id, x := range old {
		if keep[id] {
			continue
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM item_growth WHERE item_id=? AND character_id=?", x.id, role); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM items WHERE id=? AND character_id=?", x.id, role); e != nil {
			return e
		}
	}
	return nil
}
