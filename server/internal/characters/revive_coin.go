package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

var ErrNoReviveCoin = errors.New("复活币不足")

// NormalizeReviveCoins consolidates old consumable stacks before the login
// inventory snapshot. CN reads revive coins only from space 0, slot 1.
func (s *Store) NormalizeReviveCoins(ctx context.Context, role int64) (uint32, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	item, err := reviveCoinsTx(ctx, tx, role, 0)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return item.Quantity, nil
}

// Grants and migrations share the same wallet and signed client limit. Slot
// 2 belongs to a different currency, even if old data has an unexpected ID.
func reviveCoinsTx(ctx context.Context, tx *sql.Tx, role int64, add uint32) (Item, error) {
	var balance uint32
	var minimum int64
	var legacy, occupied bool
	err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(i.quantity),0),coalesce(min(i.quantity),0),
		coalesce(max(i.slot>=3),0),
		EXISTS(SELECT 1 FROM items WHERE character_id=c.id AND space=0 AND slot=1)
		  OR EXISTS(SELECT 1 FROM stackable_items WHERE character_id=c.id AND slot=1 AND template<>1)
		FROM characters c LEFT JOIN stackable_items i ON i.character_id=c.id
			AND i.template=1 AND (i.slot=1 OR i.slot>=3)
		WHERE c.id=? AND c.account='local-stage1' GROUP BY c.id`, role).
		Scan(&balance, &minimum, &legacy, &occupied)
	if err != nil {
		return Item{}, err
	}
	if occupied {
		return Item{}, fmt.Errorf("revive coin slot occupied")
	}
	if minimum < 0 || uint64(balance)+uint64(add) > math.MaxInt32 {
		return Item{}, fmt.Errorf("invalid revive coin balance")
	}
	item := Item{Slot: 1, Template: 1, Quantity: balance + add}
	if !legacy && add == 0 {
		return item, nil
	}
	if legacy {
		// Receipts must keep pointing to the live balance after the old
		// slots have been freed and possibly reused for other items.
		for _, table := range []string{"stackable_pickups", "tutorial_rewards", "revive_coin_events"} {
			var exists bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)", table).Scan(&exists); err != nil {
				return Item{}, err
			}
			if !exists {
				continue
			}
			q := "UPDATE " + table + " SET slot=1 WHERE character_id=? AND slot>=3"
			if table != "revive_coin_events" {
				q += " AND template=1"
			}
			if _, err := tx.ExecContext(ctx, q, role); err != nil {
				return Item{}, err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND template=1 AND slot>=3", role); err != nil {
			return Item{}, err
		}
	}
	if item.Quantity > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO stackable_items(character_id,slot,template,quantity)
			VALUES(?,1,1,?) ON CONFLICT(character_id,slot) DO UPDATE SET quantity=excluded.quantity`, role, item.Quantity); err != nil {
			return Item{}, err
		}
	}
	return item, nil
}

type ReviveReceipt struct {
	Charged   bool
	Item      Item // Final slot state. Zero quantity clears a depleted stack.
	Remaining uint32
}

// SpendReviveCoin spends one loose coin per death. A retry sees the current
// balance and slot contents, even after another death or a bag rearrangement.
func (s *Store) SpendReviveCoin(ctx context.Context, role int64, run string, generation uint32) (ReviveReceipt, error) {
	if role <= 0 || run == "" || generation == 0 {
		return ReviveReceipt{}, fmt.Errorf("invalid revive identity")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ReviveReceipt{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS revive_coin_events(
		character_id INTEGER NOT NULL, run TEXT NOT NULL, generation INTEGER NOT NULL, slot INTEGER NOT NULL,
		PRIMARY KEY(character_id,run,generation))`); err != nil {
		return ReviveReceipt{}, err
	}
	// Reserve the death under the write lock before checking the balance.
	// Slot zero is currency. Slot 1 takes priority, then other carried stacks
	// (including ordinary bags where template 1 is stored in slot 65).
	res, err := tx.ExecContext(ctx, `INSERT INTO revive_coin_events(character_id,run,generation,slot)
		SELECT id,?,?,coalesce((SELECT min(slot) FROM stackable_items
			WHERE character_id=? AND template=1 AND (slot=1 OR slot>=3) AND quantity>0),0)
		FROM characters WHERE id=? AND account='local-stage1'
		ON CONFLICT(character_id,run,generation) DO NOTHING`, run, generation, role, role)
	if err != nil {
		return ReviveReceipt{}, err
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return ReviveReceipt{}, err
	}
	var out ReviveReceipt
	item := &out.Item
	err = tx.QueryRowContext(ctx, `SELECT e.slot,coalesce(i.template,1),coalesce(i.quantity,0)
		FROM revive_coin_events e LEFT JOIN stackable_items i ON i.character_id=e.character_id AND i.slot=e.slot
		WHERE e.character_id=? AND e.run=? AND e.generation=?`, role, run, generation).
		Scan(&item.Slot, &item.Template, &item.Quantity)
	if err != nil {
		return ReviveReceipt{}, err
	}
	if inserted != 0 {
		if item.Slot == 0 || item.Quantity == 0 {
			return ReviveReceipt{}, ErrNoReviveCoin
		}
		if item.Quantity == 1 {
			res, err = tx.ExecContext(ctx, `DELETE FROM stackable_items
				WHERE character_id=? AND slot=? AND template=1 AND quantity=1`, role, item.Slot)
		} else {
			res, err = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=quantity-1
				WHERE character_id=? AND slot=? AND template=1 AND quantity=?`, role, item.Slot, item.Quantity)
		}
		if err != nil {
			return ReviveReceipt{}, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return ReviveReceipt{}, err
		} else if n != 1 {
			return ReviveReceipt{}, fmt.Errorf("revive coin changed in slot %d", item.Slot)
		}
		item.Quantity--
	}
	if err = tx.QueryRowContext(ctx, `SELECT coalesce(sum(quantity),0) FROM stackable_items
		WHERE character_id=? AND template=1 AND (slot=1 OR slot>=3) AND quantity>0`, role).Scan(&out.Remaining); err != nil {
		return ReviveReceipt{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReviveReceipt{}, err
	}
	out.Charged = inserted != 0
	return out, nil
}
