package characters

import (
	"context"
	"database/sql"
	"fmt"
	"math"
)

const ArmoryCapacity = 2048

type ArmoryCredit struct {
	Template, Count, Maximum uint32
}

type ArmoryStock struct {
	Template, Count uint32
}

func openArmoryTx(ctx context.Context, tx *sql.Tx, role int64) error {
	if role <= 0 {
		return fmt.Errorf("invalid armory owner")
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS character_armory_state(
  character_id INTEGER PRIMARY KEY,holy_part_set INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS character_armory_item(
  character_id INTEGER NOT NULL,item_id INTEGER NOT NULL,quantity INTEGER NOT NULL,
  PRIMARY KEY(character_id,item_id))`); err != nil {
		return err
	}
	var owned bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')", role).Scan(&owned); err != nil {
		return err
	}
	if !owned {
		return fmt.Errorf("armory owner missing")
	}
	return nil
}

// Armory initializes exactly once per character. The seed belongs to the
// journal only. It must not grant inventory items or refill consumed stock.
func (s *Store) Armory(ctx context.Context, role int64, initial []ArmoryCredit) ([]ArmoryStock, uint32, error) {
	return s.ArmoryWithHoly(ctx, role, initial, nil, nil)
}

// ArmoryWithHoly also reconciles an already unlocked character's relic set
// with the five armor slots. A worn item can never unlock a sealed journal.
func (s *Store) ArmoryWithHoly(ctx context.Context, role int64, initial []ArmoryCredit, base map[uint32]uint32, wornBase func([]Item) uint32) ([]ArmoryStock, uint32, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	holy, err := initArmoryTx(ctx, tx, role, initial)
	if err != nil {
		return nil, 0, err
	}
	if holy != 0 && len(base) > 0 {
		if wornBase != nil {
			worn, err := armoryEquipment(ctx, tx, role)
			if err != nil {
				return nil, 0, err
			}
			if current := wornBase(worn); current != 0 {
				holy = current
			}
		}
		if err = ensureHolyTx(ctx, tx, role, holy, base); err != nil {
			return nil, 0, err
		}
	}
	stock, err := armoryStockTx(ctx, tx, role)
	if err != nil {
		return nil, 0, err
	}
	return stock, holy, tx.Commit()
}

func initArmoryTx(ctx context.Context, tx *sql.Tx, role int64, initial []ArmoryCredit) (uint32, error) {
	if err := openArmoryTx(ctx, tx, role); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO character_armory_state(character_id) VALUES(?) ON CONFLICT(character_id) DO NOTHING", role)
	if err != nil {
		return 0, err
	}
	created, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if created == 1 {
		if err = applyArmoryCredits(ctx, tx, role, initial); err != nil {
			return 0, err
		}
	}
	var holy uint32
	err = tx.QueryRowContext(ctx, "SELECT holy_part_set FROM character_armory_state WHERE character_id=?", role).Scan(&holy)
	return holy, err
}

func armoryStockTx(ctx context.Context, tx *sql.Tx, role int64) ([]ArmoryStock, error) {
	rows, err := tx.QueryContext(ctx, "SELECT item_id,quantity FROM character_armory_item WHERE character_id=? ORDER BY item_id", role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stock []ArmoryStock
	for rows.Next() {
		var r ArmoryStock
		if err = rows.Scan(&r.Template, &r.Count); err != nil {
			return nil, err
		}
		if len(stock) >= ArmoryCapacity || r.Template == 0 || r.Template > math.MaxInt32 || r.Count > math.MaxInt32 {
			return nil, fmt.Errorf("invalid armory stock")
		}
		stock = append(stock, r)
	}
	return stock, rows.Err()
}

// The caller commits removal, rewards, journal credit and the replay
// receipt together. A full journal rejects that entire operation.
func addArmoryTx(ctx context.Context, tx *sql.Tx, role int64, credits []ArmoryCredit) error {
	if len(credits) == 0 {
		return nil
	}
	if err := openArmoryTx(ctx, tx, role); err != nil {
		return err
	}
	return applyArmoryCredits(ctx, tx, role, credits)
}

func applyArmoryCredits(ctx context.Context, tx *sql.Tx, role int64, credits []ArmoryCredit) error {
	if len(credits) > ArmoryCapacity {
		return fmt.Errorf("armory batch too large")
	}
	seen := make(map[uint32]bool, len(credits))
	for _, c := range credits {
		if c.Template == 0 || c.Template > math.MaxInt32 || c.Count == 0 || c.Count > math.MaxInt32 || c.Maximum == 0 || c.Maximum > math.MaxInt32 || seen[c.Template] {
			return fmt.Errorf("invalid armory addition %d", c.Template)
		}
		seen[c.Template] = true
		// Imported characters can already exceed a revised cap. Never reduce
		// their existing quantity when crediting another item.
		if _, err := tx.ExecContext(ctx, `INSERT INTO character_armory_item(character_id,item_id,quantity)
    VALUES(?,?,min(?,?)) ON CONFLICT(character_id,item_id) DO UPDATE SET
    quantity=max(quantity,min(?,quantity+excluded.quantity))`, role, c.Template, c.Count, c.Maximum, c.Maximum); err != nil {
			return err
		}
	}
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM character_armory_item WHERE character_id=?", role).Scan(&n); err != nil {
		return err
	}
	if n > ArmoryCapacity {
		return fmt.Errorf("装备库种类已达上限")
	}
	return nil
}
