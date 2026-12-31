package characters

import (
	"context"
	"database/sql"
	"fmt"

	"dnflocal/internal/catalog"
)

type OathNodeSelection struct {
	Item, Choice uint32
}

// OathNode reads the current big node, or selects it if change is non-nil.
// Returning zero without error suppresses unrelated automatic C2382 requests.
// The slot and level checks must see the same transaction as the selection.
func (s *Store) OathNode(ctx context.Context, role int64, rules *catalog.OathSelections, change *OathNodeSelection) (uint32, error) {
	if role <= 0 || rules == nil {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var worn uint32
	err = tx.QueryRowContext(ctx, `SELECT i.template FROM items i JOIN characters c ON c.id=i.character_id
		WHERE c.id=? AND c.account='local-stage1' AND c.level>=115 AND i.space=3 AND i.slot=49`, role).Scan(&worn)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	index, initial := rules.Group(worn)
	if index == 0 {
		return 0, nil
	}
	if change == nil {
		var choice uint32
		err = tx.QueryRowContext(ctx, "SELECT choice FROM oath_selections WHERE character_id=? AND oath_index=?", role, index).Scan(&choice)
		if err != nil && err != sql.ErrNoRows {
			return 0, err
		}
		if !rules.Allows(worn, choice) {
			return initial, nil
		}
		return choice, nil
	}
	if requested, _ := rules.Group(change.Item); requested != index {
		return 0, nil
	}
	if !rules.Allows(worn, change.Choice) {
		return 0, fmt.Errorf("oath %d has no big node %d", worn, change.Choice)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO oath_selections(character_id,oath_index,choice) VALUES(?,?,?)
		ON CONFLICT(character_id,oath_index) DO UPDATE SET choice=excluded.choice WHERE choice<>excluded.choice`, role, index, change.Choice)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return change.Choice, nil
}
