package characters

import (
	"bytes"
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
)

type KnightShieldState567 [5]uint32

const knightShieldSchema567 = `CREATE TABLE IF NOT EXISTS knight_shield_selection567(role INTEGER PRIMARY KEY,state BLOB NOT NULL);CREATE TABLE IF NOT EXISTS knight_shield_receipts567(role INTEGER NOT NULL,key TEXT NOT NULL,payload BLOB NOT NULL,result BLOB NOT NULL,PRIMARY KEY(role,key));`

func knightShieldRead567(ctx context.Context, tx *sql.Tx, role int64) (KnightShieldState567, error) {
	var out KnightShieldState567
	if _, e := tx.ExecContext(ctx, knightShieldSchema567); e != nil {
		return out, e
	}
	var b []byte
	e := tx.QueryRowContext(ctx, "SELECT state FROM knight_shield_selection567 WHERE role=?", role).Scan(&b)
	if e == sql.ErrNoRows { // Do not overwrite physical migrated shield rows.
		var n int
		e = tx.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE character_id=? AND (space=33 OR space=3 AND slot=24)", role).Scan(&n)
		if e != nil || n != 0 {
			return out, fmt.Errorf("existing physical shield data requires reconciliation")
		}
		return out, nil
	}
	if e != nil {
		return out, e
	}
	e = json.Unmarshal(b, &out)
	return out, e
}
func knightShieldFacts567(ctx context.Context, tx *sql.Tx, role int64) (byte, byte, byte, error) {
	var job, level byte
	var opt []byte
	e := tx.QueryRowContext(ctx, "SELECT profession,level,options FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&job, &level, &opt)
	return job, CreationGrowth(opt), level, e
}
func knightShieldValidate567(ctx context.Context, tx *sql.Tx, role int64, f *catalog.KnightShieldFeature567, v KnightShieldState567) error {
	job, growth, level, e := knightShieldFacts567(ctx, tx, role)
	if e != nil {
		return e
	}
	if job != 12 {
		return fmt.Errorf("not a knight")
	}
	seen := map[uint32]bool{}
	for _, id := range v {
		if id == 0 {
			continue
		}
		if seen[id] {
			return fmt.Errorf("duplicate shield selection")
		}
		seen[id] = true
		rule, ok := f.Rules[id]
		if !ok {
			return fmt.Errorf("not a physical shield")
		}
		if !rule.Allows(job, growth, level, func(q uint32) bool {
			var yes bool
			e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM quests WHERE character_id=? AND quest_id=? AND status='completed' AND remaining=0)", role, q).Scan(&yes)
			return e == nil && yes
		}) {
			return fmt.Errorf("shield unlock not fulfilled")
		}
	}
	return nil
}
func (s *Store) KnightShieldState567(ctx context.Context, role int64, f *catalog.KnightShieldFeature567) (KnightShieldState567, error) {
	var out KnightShieldState567
	if !f.Verified() {
		return out, fmt.Errorf("shield preview requires current source")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	out, e = knightShieldRead567(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if e = knightShieldValidate567(ctx, tx, role, f, out); e != nil {
		return out, e
	}
	if e = knightShieldPhysical567(ctx, tx, role, f, out, out); e != nil {
		return out, e
	}
	return out, tx.Commit()
}
func KnightShieldMove567(m BagMove, before KnightShieldState567) (KnightShieldState567, error) {
	after := before
	if m.Amount != 0 || m.AppearanceFlag != 0 || m.FromSlot >= 32768 || m.ToSlot >= 32768 {
		return before, fmt.Errorf("invalid shield move")
	}
	match := func(claim uint32, pos uint16) bool { return pos < 5 && (claim == 0 || claim == before[pos]) }
	switch {
	case m.FromSpace == 34 && m.ToSpace == 33 && m.ToSlot == 0 && m.FromID != 0 && match(m.ToID, 0):
		for i := 1; i < 5; i++ {
			if after[i] == m.FromID {
				after[i] = after[0]
			}
		}
		after[0] = m.FromID
	case m.FromSpace == 33 && m.ToSpace == 33 && m.FromSlot < 5 && m.ToSlot < 5 && m.FromSlot != m.ToSlot && (m.FromSlot == 0 || m.ToSlot == 0) && before[m.FromSlot] != 0 && match(m.FromID, m.FromSlot) && match(m.ToID, m.ToSlot):
		after[m.FromSlot], after[m.ToSlot] = after[m.ToSlot], after[m.FromSlot]
	case m.FromSpace == 33 && m.FromSlot == 0 && m.ToSpace == 34 && match(m.FromID, 0):
		after[0] = 0
	default:
		return before, fmt.Errorf("unsupported shield move")
	}
	return after, nil
}
func (s *Store) KnightShieldChange567(ctx context.Context, role int64, f *catalog.KnightShieldFeature567, key string, payload []byte, scene bool, favorites *KnightShieldState567, move *BagMove) (KnightShieldState567, error) {
	var out KnightShieldState567
	if !f.Verified() || !scene || role <= 0 || key == "" || len(payload) > 32 || (favorites == nil) == (move == nil) {
		return out, fmt.Errorf("shield selection unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	before, e := knightShieldRead567(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if e = knightShieldValidate567(ctx, tx, role, f, before); e != nil {
		return out, e
	}
	var prev, data []byte
	e = tx.QueryRowContext(ctx, "SELECT payload,result FROM knight_shield_receipts567 WHERE role=? AND key=?", role, key).Scan(&prev, &data)
	if e == nil {
		if !bytes.Equal(prev, payload) {
			return out, fmt.Errorf("shield replay conflict")
		}
		if e = json.Unmarshal(data, &out); e != nil {
			return out, e
		}
		if e = knightShieldPhysical567(ctx, tx, role, f, before, before); e != nil {
			return out, e
		}
		return before, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	if favorites != nil {
		out = *favorites
		if out[0] != before[0] {
			return out, fmt.Errorf("favorites cannot replace active shield")
		}
	} else {
		out, e = KnightShieldMove567(*move, before)
		if e != nil {
			return out, e
		}
	}
	if e = knightShieldValidate567(ctx, tx, role, f, out); e != nil {
		return out, e
	}
	if e = knightShieldPhysical567(ctx, tx, role, f, before, out); e != nil {
		return out, e
	}
	data, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO knight_shield_selection567 VALUES(?,?) ON CONFLICT(role) DO UPDATE SET state=excluded.state", role, data); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO knight_shield_receipts567 VALUES(?,?,?,?)", role, key, payload, data); e != nil {
		return out, e
	}

	return out, tx.Commit()
}
