package characters

import (
	"context"
	"database/sql"
)

// Read only the claimed carried-stack endpoint, not the full inventory.
func (s *Store) BagStackableTemplate567(ctx context.Context, role int64, slot uint16) (uint32, error) {
	var template uint32
	e := s.db.QueryRowContext(ctx, `SELECT template FROM stackable_items WHERE character_id=? AND slot=? AND quantity>0`, role, slot).Scan(&template)
	if e == sql.ErrNoRows {
		return 0, nil
	}
	return template, e
}
