package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"fmt"
)

// Actual unlimited items never decrement. The old C# handler uses native
// client-owned stat appendage and cooldown and does not persist a cooldown for
// these auto-use items: their PVF maintenance flags may clear across scenes.
func (s *Store) UseUnlimitedStatPotion567(ctx context.Context, role int64, slot uint16, rule catalog.UnlimitedStatPotion567) (Item, error) {
	if role <= 0 || slot < 3 || slot > 8 || rule.Template == 0 || rule.Group == 0 || rule.CooldownMS == 0 || rule.DurationMS == 0 || len(rule.Changes) == 0 {
		return Item{}, fmt.Errorf("unlimited potion requires owned quick-slot item")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Item{}, e
	}
	defer tx.Rollback()
	var lv uint32
	if e = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&lv); e != nil {
		return Item{}, e
	}
	if lv < rule.MinimumLevel {
		return Item{}, fmt.Errorf("unlimited potion minimum level")
	}
	out := Item{Space: 0, Slot: slot, Template: rule.Template}
	if e = tx.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=1`, role, slot, rule.Template).Scan(&out.Quantity); e != nil {
		return Item{}, e
	}
	return out, tx.Commit()
}
