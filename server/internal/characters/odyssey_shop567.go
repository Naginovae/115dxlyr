package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"

	"dnflocal/internal/catalog"
)

// Graduating clears the live selection mode. Retain access to the character's
// remaining Odyssey currency and boxes using the original creation options.
func (s *Store) OdysseyShopEligible567(ctx context.Context, role int64) (bool, error) {
	return odysseyShopEligible567(ctx, s.db, role)
}

func odysseyShopEligible567(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, role int64) (bool, error) {
	var options []byte
	if err := db.QueryRowContext(ctx, "SELECT options FROM characters WHERE id=?", role).Scan(&options); err != nil {
		return false, err
	}
	if CharacterMode(options) == CharacterModeOdyssey {
		return true, nil
	}
	var migrated bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='odyssey_graduates567')").Scan(&migrated); err != nil || !migrated {
		return false, err
	}
	err := db.QueryRowContext(ctx, "SELECT original_options FROM odyssey_graduates567 WHERE character_id=?", role).Scan(&options)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil && CharacterMode(options) == CharacterModeOdyssey, err
}

var (
	ErrOdysseyShopRole567  = errors.New("not an Odyssey character or graduate")
	ErrOdysseyShopLimit567 = errors.New("Odyssey character purchase limit reached")
)

const odysseyShopSchema567 = `CREATE TABLE IF NOT EXISTS odyssey_shop567(
 character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
 stamina_bought INTEGER NOT NULL DEFAULT 0 CHECK(stamina_bought>=0))`

// A currency can open the shop in town without targeting an NPC. Keep the
// relaxed NPC check local to this [ignore verification of the area] shop.
func validOdysseyBuy567(r BuyRequest) bool {
	if r.Shop != catalog.OdysseyShopID567 || r.Template == 0 || r.Quantity == 0 || r.Quantity > 9999 ||
		r.NPC != 0 && r.NPC != catalog.OdysseyShopNPC567 {
		return false
	}
	switch r.PacketType {
	case 0, 3, 4, 7, 9, 10, 16, 36:
		return true
	}
	return false
}

func DecodeOdysseyBuy567(body []byte) (BuyRequest, error) {
	r, err := decodeBuyEnvelope(body)
	if err == nil && (len(body) != 24 || !validOdysseyBuy567(r)) {
		err = fmt.Errorf("invalid Odyssey shop request")
	}
	return r, err
}

func (s *Store) OdysseyStaminaBought567(ctx context.Context, role int64) (uint32, error) {
	if _, err := s.db.ExecContext(ctx, odysseyShopSchema567); err != nil {
		return 0, err
	}
	var n uint32
	err := s.db.QueryRowContext(ctx, "SELECT stamina_bought FROM odyssey_shop567 WHERE character_id=?", role).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return n, err
}

// One transaction reserves the character's cumulative quota, takes the
// price per exchange, then places the full group. Check space after paying
// so that trading the last coin or unopened box can free a bag slot.
func (s *Store) BuyOdyssey567(ctx context.Context, role int64, shop catalog.OdysseyShop567, r BuyRequest) (Item, uint32, error) {
	o, ok := shop.Offer(r.Slot, r.Template)
	if !ok || !validOdysseyBuy567(r) || role <= 0 || o.Units == 0 || o.Cost.Amount == 0 ||
		uint64(r.Quantity)*uint64(o.Units) > 9999 || uint64(r.Quantity)*uint64(o.Cost.Amount) > math.MaxUint32 {
		return Item{}, 0, fmt.Errorf("invalid Odyssey exchange")
	}
	lo, hi, ok := StackableSlotRange(o.Kind)
	if !ok {
		return Item{}, 0, fmt.Errorf("invalid Odyssey item category")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, 0, err
	}
	defer tx.Rollback()
	eligible, err := odysseyShopEligible567(ctx, tx, role)
	if err != nil {
		return Item{}, 0, err
	}
	var level, gold uint32
	if err = tx.QueryRowContext(ctx, "SELECT c.level,COALESCE(w.gold,0) FROM characters c LEFT JOIN wallets w ON w.character_id=c.id WHERE c.id=?", role).Scan(&level, &gold); err != nil {
		return Item{}, 0, err
	}
	if !eligible || level < uint32(o.MinimumLevel) {
		return Item{}, 0, ErrOdysseyShopRole567
	}
	if o.Limit != 0 {
		if r.Quantity > o.Limit {
			return Item{}, 0, ErrOdysseyShopLimit567
		}
		if _, err := tx.ExecContext(ctx, odysseyShopSchema567); err != nil {
			return Item{}, 0, err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO odyssey_shop567(character_id,stamina_bought) VALUES(?,?) "+
			"ON CONFLICT(character_id) DO UPDATE SET stamina_bought=stamina_bought+excluded.stamina_bought WHERE stamina_bought+excluded.stamina_bought<=?", role, r.Quantity, o.Limit)
		if err != nil {
			return Item{}, 0, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return Item{}, 0, err
		} else if n != 1 {
			return Item{}, 0, ErrOdysseyShopLimit567
		}
	}
	cost := DungeonEntryCost{Amount: o.Cost.Amount * r.Quantity, Alternatives: []DungeonEntryMaterial{{Template: o.Cost.Template}}}
	if _, err = planDungeonMaterials(ctx, tx, role, []DungeonEntryCost{cost}, true); err != nil {
		if _, denied := err.(*DungeonEntryDenied); denied {
			missing := &MissingMaterialError{Template: o.Cost.Template, Need: uint64(cost.Amount)}
			if err = tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(quantity),0) FROM stackable_items WHERE character_id=? AND template=?", role, o.Cost.Template).Scan(&missing.Have); err == nil {
				err = missing
			}
		}
		return Item{}, 0, err
	}
	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return Item{}, 0, err
	}
	item, err := placeStackable(ctx, tx, role, r.Template, r.Quantity*o.Units, o.StackLimit, lo, hi, used)
	if err != nil {
		return Item{}, 0, err
	}
	return item, gold, tx.Commit()
}
