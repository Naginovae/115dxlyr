package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

const odysseyFrameSchema = `CREATE TABLE IF NOT EXISTS odyssey_frame567(
 character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
 selected INTEGER NOT NULL DEFAULT 0 CHECK(selected IN (0,1)))`

func (s *Store) OdysseyFrame(ctx context.Context, role int64) (owned, selected bool, err error) {
	if _, err = s.db.ExecContext(ctx, odysseyFrameSchema); err != nil {
		return false, false, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT selected FROM odyssey_frame567 WHERE character_id=?", role).Scan(&selected)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return err == nil, selected, err
}

func (s *Store) SelectOdysseyFrame(ctx context.Context, role int64, selected bool) error {
	if _, err := s.db.ExecContext(ctx, odysseyFrameSchema); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, "UPDATE odyssey_frame567 SET selected=? WHERE character_id=?", selected, role)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("Odyssey team frame not owned")
	}
	return nil
}

// The frame costs one item only on first registration. The journey record
// is reusable, with one persistent per-character timer across all copies.
func (s *Store) UseOdysseyKeepsake(ctx context.Context, role int64, slot uint16, id uint32, now time.Time) (Item, error) {
	item := Item{Slot: slot, Template: id}
	if role <= 0 || !compatibleBagSlot(catalog.Item{Kind: "[waste]", Stackable: true}, slot) {
		return Item{}, fmt.Errorf("invalid Odyssey item slot")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity>0`, role, slot, id).Scan(&item.Quantity); err != nil {
		return Item{}, err
	}
	switch id {
	case 10420562:
		if _, err = tx.ExecContext(ctx, odysseyFrameSchema); err != nil {
			return Item{}, err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO odyssey_frame567(character_id) VALUES(?) ON CONFLICT(character_id) DO NOTHING", role)
		if err != nil {
			return Item{}, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return Item{}, err
		} else if n != 1 {
			return Item{}, fmt.Errorf("已拥有奥德赛队伍边框")
		}
		item, err = consumeMedicine(ctx, tx, role, slot, id)
		if err != nil {
			return Item{}, err
		}
	case 10420563:
		res, err := tx.ExecContext(ctx, `INSERT INTO character_item_cooldown(character_id,cooldown_key,until_ms) VALUES(?, 'item:10420563', ?)
			ON CONFLICT(character_id,cooldown_key) DO UPDATE SET until_ms=excluded.until_ms WHERE until_ms<=?`, role, now.Add(30*time.Minute).UnixMilli(), now.UnixMilli())
		if err != nil {
			return Item{}, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return Item{}, err
		} else if n != 1 {
			return Item{}, ErrMedicineCooldown
		}
	default:
		return Item{}, fmt.Errorf("unknown Odyssey keepsake")
	}
	return item, tx.Commit()
}
