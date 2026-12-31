package characters

import (
	"context"
	"database/sql"
	"errors"
)

// CN [account megaphone] is account-bound but spent from the speaker's bag.
const ServerMegaphone uint32 = 490709218

var ErrMegaphoneLevel = errors.New("server megaphone requires level 50")

// C17 has no item slot. Select a stack and spend one in the same transaction,
// including the level check, so a moved item or another character cannot pay.
func (s *Store) UseServerMegaphone(ctx context.Context, role int64) (Item, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	var level int
	if err := tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&level); err != nil {
		return Item{}, err
	}
	if level < 50 {
		return Item{}, ErrMegaphoneLevel
	}
	lo, hi, _ := StackableSlotRange("[waste]")
	var slot uint16
	err = tx.QueryRowContext(ctx, `SELECT slot FROM stackable_items
        WHERE character_id=? AND template=? AND quantity>0 AND (slot BETWEEN 3 AND 8 OR slot BETWEEN ? AND ?)
        ORDER BY slot LIMIT 1`, role, ServerMegaphone, lo, hi).Scan(&slot)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrInsufficientStack
	}
	if err != nil {
		return Item{}, err
	}
	item, err := consumeMedicine(ctx, tx, role, slot, ServerMegaphone)
	if err != nil {
		return Item{}, err
	}
	return item, tx.Commit()
}
