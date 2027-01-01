package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"time"
)

// EnableOddInventoryCompatibility is called at startup for the matching 56.7.15 client.
func (s *Store) EnableOddInventoryCompatibility(lookup func(uint32) (catalog.Item, bool), job func(byte) string) {
	s.oddLookup = lookup
	s.oddJob = job
}
func (s *Store) OddInventoryEnabled() bool { return s.oddLookup != nil }
func (s *Store) oddRule(id uint32) (catalog.OddInventoryRule, bool) {
	if s.oddLookup == nil {
		return catalog.OddInventoryRule{}, false
	}
	d, ok := s.oddLookup(id)
	if !ok || d.ID != id {
		return catalog.OddInventoryRule{}, false
	}
	return catalog.ReadOddInventoryRule(d)
}
func (s *Store) oddRole(ctx context.Context, tx *sql.Tx, role int64) (byte, string, error) {
	var l, p byte
	err := tx.QueryRowContext(ctx, `SELECT level,profession FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'`, role).Scan(&l, &p)
	j := ""
	if s.oddJob != nil {
		j = s.oddJob(p)
	}
	return l, j, err
}
func oddFreeSlot(ctx context.Context, tx *sql.Tx, role int64, rule catalog.OddInventoryRule) (uint16, error) {
	a, b := rule.BagRange()
	for slot := a; slot <= b; slot++ {
		var occupied bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space=47 AND slot=?)`, role, slot).Scan(&occupied); err != nil {
			return 0, err
		}
		if !occupied {
			return slot, nil
		}
	}
	return 0, fmt.Errorf("odd inventory full")
}

// RestoreMigratedOdds materializes only the original private migration rows,
// exactly once. Receipt survives future sale/removal, preventing resurrection.
// Importing an occupied worn slot falls back to a legal bag slot, never overwrites.
// Already claimed jades wrongly routed to the ordinary bag are moved in place.
func (s *Store) RestoreMigratedOdds(ctx context.Context, role int64) (restored, relocated int, err error) {
	if !s.OddInventoryEnabled() {
		return 0, 0, fmt.Errorf("odd inventory compatibility disabled")
	}
	if _, err = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS migration_odd_receipts(original_id INTEGER PRIMARY KEY,character_id INTEGER NOT NULL,item_id INTEGER NOT NULL)`); err != nil {
		return
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	level, job, err := s.oddRole(ctx, tx, role)
	if err != nil {
		return 0, 0, err
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='migration_item_map')`).Scan(&exists); err != nil {
		return 0, 0, err
	}
	type entry struct {
		id       int64
		template uint32
		slot     uint16
		quantity uint32
		state    []byte
	}
	var entries []entry
	if exists {
		rows, e := tx.QueryContext(ctx, `SELECT original_id,template,slot,quantity,raw_state FROM migration_item_map WHERE character_id=? AND space=47 AND disposition='pending_container' AND NOT EXISTS(SELECT 1 FROM migration_odd_receipts r WHERE r.original_id=migration_item_map.original_id) ORDER BY original_id`, role)
		if e != nil {
			return 0, 0, e
		}
		for rows.Next() {
			var v entry
			if e = rows.Scan(&v.id, &v.template, &v.slot, &v.quantity, &v.state); e != nil {
				rows.Close()
				return 0, 0, e
			}
			entries = append(entries, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return 0, 0, e
		}
	}
	for _, v := range entries {
		rule, ok := s.oddRule(v.template)
		if !ok || v.quantity != 1 || len(v.state) != 212 || binary.LittleEndian.Uint32(v.state[2:6]) != v.template {
			return 0, 0, fmt.Errorf("invalid migrated odd %d template %d", v.id, v.template)
		}
		origin := fmt.Sprintf("csharp-migration:%d", v.id)
		var itemID, owner int64
		var existingTemplate uint32
		e := tx.QueryRowContext(ctx, `SELECT id,character_id,template FROM items WHERE origin=?`, origin).Scan(&itemID, &owner, &existingTemplate)
		if e == nil {
			if owner != role || existingTemplate != v.template {
				return 0, 0, fmt.Errorf("odd receipt identity mismatch")
			}
		} else if e == sql.ErrNoRows {
			slot := v.slot
			var occupied bool
			if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space=47 AND slot=?)`, role, slot).Scan(&occupied); e != nil {
				return 0, 0, e
			}
			if occupied || !rule.Fits(slot, level, job) {
				slot, e = oddFreeSlot(ctx, tx, role, rule)
				if e != nil {
					return 0, 0, e
				}
			}
			if e = tx.QueryRowContext(ctx, `INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,47,?,?,?,?) RETURNING id`, role, slot, v.template, binary.LittleEndian.Uint16(v.state[11:13]), origin).Scan(&itemID); e != nil {
				return 0, 0, e
			}
			if _, e = tx.ExecContext(ctx, `INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)`, itemID, role, v.state, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
				return 0, 0, e
			}
			restored++
		} else {
			return 0, 0, e
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO migration_odd_receipts VALUES(?,?,?)`, v.id, role, itemID); e != nil {
			return 0, 0, e
		}
	}
	// Classify all normal-bag items using the target PVF. Preserve stable id,
	// origin, state, random options and any other associated data.
	rows, e := tx.QueryContext(ctx, `SELECT id,template FROM items WHERE character_id=? AND space=0 ORDER BY slot`, role)
	if e != nil {
		return 0, 0, e
	}
	var bag []entry
	for rows.Next() {
		var v entry
		if e = rows.Scan(&v.id, &v.template); e != nil {
			rows.Close()
			return 0, 0, e
		}
		bag = append(bag, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, 0, e
	}
	for _, v := range bag {
		r, ok := s.oddRule(v.template)
		if !ok {
			continue
		}
		slot, e := oddFreeSlot(ctx, tx, role, r)
		if e != nil {
			return 0, 0, e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE items SET space=47,slot=? WHERE id=? AND character_id=? AND space=0`, slot, v.id, role); e != nil {
			return 0, 0, e
		}
		relocated++
	}
	if err = tx.Commit(); err != nil {
		return 0, 0, err
	}
	return restored, relocated, nil
}

// SwapOddEquipment validates both real identities and mount ranges in the same
// transaction. Unlike ordinary bag moves, it never accepts a blind occupied
// target. Neither raw state nor instance IDs are recreated.
func (s *Store) SwapOddEquipment(ctx context.Context, role int64, move BagMove, previews ...EquipmentPreview) (EquipmentSwapResult, error) {
	if !s.OddInventoryEnabled() || move.FromSpace != 47 || move.ToSpace != 47 || move.FromID == 0 || move.Amount > 1 || move.FromSlot > 208 || move.ToSlot > 208 {
		return EquipmentSwapResult{}, fmt.Errorf("invalid odd exchange")
	}
	validate := func(tx *sql.Tx, a, b Item, occupied bool) error {
		if occupied != (move.ToID != 0) {
			return fmt.Errorf("stale odd destination")
		}
		level, job, e := s.oddRole(ctx, tx, role)
		if e != nil {
			return e
		}
		check := func(i Item, slot uint16) bool { r, ok := s.oddRule(i.Template); return ok && r.Fits(slot, level, job) }
		if !check(a, move.FromSlot) || !check(a, move.ToSlot) || occupied && (!check(b, move.ToSlot) || !check(b, move.FromSlot)) {
			return fmt.Errorf("odd mount or level mismatch")
		}
		return nil
	}
	return s.swapEquipmentSlots(ctx, role, 47, move.FromSlot, 47, move.ToSlot, move.FromID, move.ToID, validate, previews...)
}

func (s *Store) placeMailedOdd(ctx context.Context, tx *sql.Tx, role int64, a MailAttachment, origin string) error {
	r, ok := s.oddRule(a.Template)
	if !ok || !a.Equipment || a.Avatar || a.Count != 1 {
		return fmt.Errorf("invalid odd mail attachment")
	}
	slot, err := oddFreeSlot(ctx, tx, role, r)
	if err != nil {
		return err
	}
	var id int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,47,?,?,?,?) RETURNING id`, role, slot, a.Template, a.Durability, origin).Scan(&id); err != nil {
		return err
	}
	if a.migrated || a.hasGrowth() {
		return a.saveGrowth(ctx, tx, role, Item{ID: id, Space: 47, Slot: slot, Template: a.Template, Durability: a.Durability})
	}
	// A new unmodified jade has no migration state. Persist an explicit base
	// record here, not during refresh (where missing data must remain an error).
	state := make([]byte, 212)
	binary.LittleEndian.PutUint16(state[0:2], slot)
	binary.LittleEndian.PutUint32(state[2:6], a.Template)
	binary.LittleEndian.PutUint16(state[11:13], a.Durability)
	_, err = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", id, role, state, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}
