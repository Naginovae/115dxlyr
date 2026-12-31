package characters

import (
	"context"
	"database/sql"
	"fmt"

	"dnflocal/internal/catalog"
)

// SwapOathEquipment moves one existing instance between the equipment bag
// and the oath page, or between two sockets. Preserve items.id, origin,
// growth and option rows. In particular, do not materialize another item
// when unequipping a primer or replacing an oath.
func (s *Store) SwapOathEquipment(ctx context.Context, role int64, fromSpace byte, fromSlot uint16, toSpace byte, toSlot uint16, sourceTemplate, destinationTemplate uint32, lookup func(uint32) (catalog.Item, bool), previews ...EquipmentPreview) (EquipmentSwapResult, error) {
	valid := func(space byte, slot uint16) bool {
		return space == 3 && catalog.IsOathSlot(slot) || space == 0 && slot >= 9 && slot <= 64
	}
	if role <= 0 || lookup == nil || sourceTemplate == 0 || fromSpace == 0 && toSpace == 0 ||
		!valid(fromSpace, fromSlot) || !valid(toSpace, toSlot) {
		return EquipmentSwapResult{}, fmt.Errorf("invalid oath equipment exchange")
	}
	validate := func(tx *sql.Tx, source, destination Item, occupied bool) error {
		var level byte
		if err := tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&level); err != nil {
			return err
		}
		check := func(item Item, space byte, slot uint16) error {
			def, known := lookup(item.Template)
			if !known || def.ID != item.Template || !catalog.IsOathEquipment(def) {
				return fmt.Errorf("invalid oath equipment template %d", item.Template)
			}
			if space == 3 {
				if !catalog.OathSlotFits(def, slot, level) {
					return fmt.Errorf("oath equipment %d does not fit slot %d at level %d", item.Template, slot, level)
				}
				return nil
			}
			// A legacy GM stack in the equipment page still occupies its slot.
			var stack bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stackable_items WHERE character_id=? AND slot=?)", role, slot).Scan(&stack); err != nil {
				return err
			}
			if stack {
				return fmt.Errorf("oath bag destination %d contains a stack", slot)
			}
			return nil
		}
		if err := check(source, toSpace, toSlot); err != nil {
			return err
		}
		if occupied {
			// A blind target (destinationTemplate == 0) may hold real gear.
			// Check the return path as strictly as the requested move.
			return check(destination, fromSpace, fromSlot)
		}
		return nil
	}
	return s.swapEquipmentSlots(ctx, role, fromSpace, fromSlot, toSpace, toSlot, sourceTemplate, destinationTemplate, validate, previews...)
}
