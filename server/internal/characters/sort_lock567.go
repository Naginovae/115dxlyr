package characters

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Only native 212-byte equipment rows are supported; V7 stackables have
// no core to set byte96. Security lock byte109 is not a sort lock.
func SetSortLockCore567(core []byte, enabled bool) ([]byte, error) {
	if len(core) != 212 {
		return nil, fmt.Errorf("missing native sort-lock state")
	}
	out := bytes.Clone(core)
	out[96] = 0
	if enabled {
		out[96] = 1
	}
	return out, nil
}
func IsSortLocked567(core []byte) bool { return len(core) == 212 && core[96] != 0 }
func sortLockSpace567(space byte, slot uint16, enabled bool) bool {
	switch space {
	case 0, 1, 2, 7, 12, 47, 48, 49:
		return !(enabled && space == 47 && slot >= 200 && slot <= 208)
	}
	return false
}
func (s *Store) CommitSortLock567(ctx context.Context, role int64, before Item, enabled bool, key string, hash, reply []byte) (EnhanceResult, error) {
	var zero EnhanceResult
	if role <= 0 || key == "" || len(hash) != 32 || len(reply) != 8 || reply[0] != 1 || before.ID <= 0 || !sortLockSpace567(before.Space, before.Slot, enabled) {
		return zero, fmt.Errorf("invalid sort-lock owner or address")
	}
	after, e := SetSortLockCore567(before.State, enabled)
	if e != nil {
		return zero, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	var previous, resp []byte
	e = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?`, role, key).Scan(&previous, &resp)
	if e == nil {
		if !bytes.Equal(previous, hash) {
			return zero, fmt.Errorf("sort-lock receipt conflict")
		}
		return EnhanceResult{Response: resp, Replayed: true}, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return zero, e
	}
	var current []byte
	var template uint32
	if e = tx.QueryRowContext(ctx, `SELECT i.template,g.state FROM items i JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id JOIN characters c ON c.id=i.character_id WHERE i.id=? AND i.character_id=? AND i.space=? AND i.slot=? AND c.account='local-stage1'`, before.ID, role, before.Space, before.Slot).Scan(&template, &current); e != nil {
		return zero, e
	}
	if template != before.Template || !bytes.Equal(current, before.State) {
		return zero, fmt.Errorf("sort-lock target changed")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, e := tx.ExecContext(ctx, `UPDATE item_growth SET state=?,updated_at=? WHERE item_id=? AND character_id=?`, after, now, before.ID, role)
	if e != nil {
		return zero, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return zero, fmt.Errorf("sort lock owner changed")
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)`, role, key, hash, reply, now); e != nil {
		return zero, e
	}
	return EnhanceResult{Response: bytes.Clone(reply)}, tx.Commit()
}
