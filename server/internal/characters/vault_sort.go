package characters

import (
	"context"
	"fmt"
)

// SortVault applies a validated old->new permutation. Negative staging slots
// avoid unique-key collisions during cycles without replacing item instances.
func (s *Store) SortVault(ctx context.Context, role int64, space byte, to []uint16) error {
	if !IsVaultSpace(space) || len(to) > 264 {
		return fmt.Errorf("无效金库整理请求")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = s.ensureVaultTables(ctx, tx); e != nil {
		return e
	}
	v, e := s.vaultAddress(ctx, tx, role, space)
	if e != nil {
		return e
	}
	if v.slots == 0 {
		return fmt.Errorf("请先开通金库")
	}
	seen := make([]bool, len(to))
	for i, j := range to {
		if int(j) >= len(to) || seen[j] || (j >= v.slots && int(j) != i) {
			return fmt.Errorf("金库整理位置无效")
		}
		seen[j] = true
	}
	for _, table := range []string{"items", stackTable(space)} {
		query := "UPDATE " + table + " SET slot=? WHERE character_id=? AND slot=?"
		if table == "items" {
			query += fmt.Sprintf(" AND space=%d", space)
		}
		for i, j := range to {
			if i != int(j) {
				if _, e = tx.ExecContext(ctx, query, -1-int(j), v.owner, i); e != nil {
					return e
				}
			}
		}
		for i, j := range to {
			if i != int(j) {
				if _, e = tx.ExecContext(ctx, query, j, v.owner, -1-int(j)); e != nil {
					return e
				}
			}
		}
	}
	return tx.Commit()
}
