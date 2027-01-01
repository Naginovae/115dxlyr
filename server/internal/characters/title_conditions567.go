package characters

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"dnflocal/internal/catalog"
)

// Evaluate only real persisted equipment and inventory in the same transaction
// as the title receipt. The request's delta is never evidence of these facts.
func titleConditionReady567(ctx context.Context, tx *sql.Tx, role int64, c catalog.TitleCondition567, lookup func(uint32) (catalog.Item, bool)) (bool, error) {
	var level uint32
	var awakening byte
	if err := tx.QueryRowContext(ctx, "SELECT level,awakening FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&level, &awakening); err != nil {
		return false, err
	}
	if level < c.MinimumLevel || level > c.MaximumLevel {
		return false, nil
	}
	if c.Awakening > 0 {
		return awakening >= c.Awakening, nil
	}
	if len(c.Equipment) > 0 || c.AvatarCount > 0 {
		if lookup == nil {
			return false, fmt.Errorf("conditional title missing native equipment source")
		}
		rows, err := tx.QueryContext(ctx, "SELECT space,slot,template FROM items WHERE character_id=? AND space IN (1,3)", role)
		if err != nil {
			return false, err
		}
		defer rows.Close()
		worn := map[uint16]uint32{}
		var count uint32
		for rows.Next() {
			var space byte
			var slot uint16
			var template uint32
			if err = rows.Scan(&space, &slot, &template); err != nil {
				return false, err
			}
			if space == 3 {
				worn[slot] = template
			}
			if c.AvatarCount > 0 && (space == 1 || space == 3 && slot < 12) {
				if d, ok := lookup(template); ok && !d.Stackable && strings.HasSuffix(d.Kind, " avatar]") {
					count++
				}
			}
		}
		if err = rows.Err(); err != nil {
			return false, err
		}
		rows.Close()
		if c.AvatarCount > 0 {
			return count >= c.AvatarCount, nil
		}
		for _, r := range c.Equipment {
			id := worn[r.Slot]
			if id == 0 {
				return false, nil
			}
			d, ok := lookup(id)
			if !ok || d.Stackable || d.Kind != r.Kind || d.MinimumLevel < r.Level {
				return false, nil
			}
			rar := catalog.SectionTokens(d.Source, "[rarity]")
			if len(rar) != 1 || rar[0].Type != 0 {
				return false, fmt.Errorf("conditional title missing rarity for %d", id)
			}
			q := rar[0].Value
			if r.Clone {
				if q != 2 && q != 3 {
					return false, nil
				}
				clear := false
				for _, x := range catalog.SectionTokens(d.Source, "[item category]") {
					if x.Text == "clear avatar" {
						clear = true
					}
				}
				if !clear {
					return false, nil
				}
			} else {
				// Actual CN quest text explicitly excludes Chronicle (5).
				// Legendary (6), Epic (4), and current Primeval (8) qualify.
				if q < r.Rarity || !(q == 2 || q == 3 || q == 4 || q == 6 || q == 8) {
					return false, nil
				}
			}
		}
		return true, nil
	}
	if len(c.Materials) > 0 {
		account, active, err := sharedMaterialAccount(ctx, tx, role)
		if err != nil {
			return false, err
		}
		for _, r := range c.Materials {
			var n uint64
			if _, shared := catalog.SharedMaterialSlot(r.Template); active && shared {
				q, err := sharedMaterialBalance(ctx, tx, account, r.Template)
				if err != nil {
					return false, err
				}
				n = uint64(q)
			} else {
				if err = tx.QueryRowContext(ctx, "SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=?", role, r.Template).Scan(&n); err != nil {
					return false, err
				}
			}
			if n < uint64(r.Quantity) {
				return false, nil
			}
		}
		return true, nil
	}
	return false, fmt.Errorf("empty title condition")
}
