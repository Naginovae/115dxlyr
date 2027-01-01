package characters

import (
	"context"
	"database/sql"
	"fmt"
	"math"
)

const FirstStarShard567 uint32 = 10415215

func (s *Store) StarShardCounts567(ctx context.Context, role int64) ([12]uint32, error) {
	var out [12]uint32
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return out, e
	}
	add := func(table, q string, owner any) error {
		var exists bool
		if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name=?)", table).Scan(&exists); e != nil || !exists {
			return e
		}
		rows, e := tx.QueryContext(ctx, q, owner, FirstStarShard567, FirstStarShard567+11)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			var n uint64
			if e = rows.Scan(&id, &n); e != nil {
				return e
			}
			if id < FirstStarShard567 || id > FirstStarShard567+11 {
				return fmt.Errorf("bad shard identity")
			}
			idx := id - FirstStarShard567
			out[idx] = uint32(min(uint64(out[idx])+n, uint64(math.MaxUint32)))
		}
		return rows.Err()
	}
	if e = add("stackable_items", "SELECT template,quantity FROM stackable_items WHERE character_id=? AND template BETWEEN ? AND ?", role); e != nil {
		return out, e
	}
	if e = add("account_material_native", "SELECT template,quantity FROM account_material_native WHERE account=? AND template BETWEEN ? AND ?", a); e != nil {
		return out, e
	}
	// Only authoritative live ledgers, never duplicate archived migration rows.
	for _, v := range []struct{ t, q string }{{"account_vault_items", "SELECT template,quantity FROM account_vault_items WHERE account=? AND template BETWEEN ? AND ?"}, {"account_common_567", "SELECT template,quantity FROM account_common_567 WHERE account=? AND template BETWEEN ? AND ?"}} {
		if e = add(v.t, v.q, a); e != nil {
			return out, e
		}
	}
	return out, tx.Commit()
}
