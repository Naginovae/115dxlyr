package characters

import (
	"context"
	"database/sql"
	"fmt"

	"dnflocal/internal/catalog"
)

// CreatureAddress routes all pet-bag requests here, even invalid high slots,
// so none of them can fall through to a generic inventory move.
func CreatureAddress(space byte, slot uint16) bool {
	return space == CreatureSpace || space == 3 && ((slot >= 26 && slot <= 29) || slot == 33)
}

func creatureFits(kind string, space byte, slot uint16) bool {
	if !IsCreatureKind(kind) {
		return false
	}
	if space == CreatureSpace {
		first, last := creatureRange(kind)
		return int(slot) >= first && int(slot) <= last
	}
	if space != 3 {
		return false
	}
	switch slot {
	case 26, 33:
		return kind == "[creature]"
	case 27:
		return kind == "[artifact red]"
	case 28:
		return kind == "[artifact blue]"
	case 29:
		return kind == "[artifact green]"
	}
	return false
}

// MoveCreature validates the source and the return path inside the same
// transaction. A pet's key belongs to its item instance, not its slot.
func (s *Store) MoveCreature(ctx context.Context, role int64, m BagMove, lookup func(uint32) (catalog.Item, bool)) error {
	if role <= 0 || lookup == nil || m.Amount > 1 || m.FromID == 0 && m.ToID == 0 ||
		!CreatureAddress(m.FromSpace, m.FromSlot) || !CreatureAddress(m.ToSpace, m.ToSlot) {
		return fmt.Errorf("invalid creature move")
	}
	// An empty endpoint may be first on the wire.
	if m.FromID == 0 {
		m.FromSpace, m.ToSpace = m.ToSpace, m.FromSpace
		m.FromSlot, m.ToSlot = m.ToSlot, m.FromSlot
		m.FromID, m.ToID = m.ToID, m.FromID
	}
	validate := func(tx *sql.Tx, from, to Item, occupied bool) error {
		if occupied != (m.ToID != 0) {
			return fmt.Errorf("stale creature destination")
		}
		var level byte
		if err := tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&level); err != nil {
			return err
		}
		check := func(item Item, space byte, slot uint16) error {
			def, ok := lookup(item.Template)
			if !ok || def.ID != item.Template || def.Stackable || !SupportedCreature(item.Template, def.Kind) ||
				!creatureFits(def.Kind, item.Space, item.Slot) || !creatureFits(def.Kind, space, slot) {
				return fmt.Errorf("creature item %d incompatible with slot %d/%d", item.Template, space, slot)
			}
			if def.Kind == "[creature]" {
				var exists bool
				if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM item_creature WHERE item_id=?)", item.ID).Scan(&exists); err != nil {
					return err
				}
				if !exists && !(petEnabled567 && PetEgg567(item.Template) && space == 7 && item.Space == 7) {
					return fmt.Errorf("missing creature state for instance %d", item.ID)
				}
			}
			if space == 3 {
				if int32(level) < def.MinimumLevel {
					return fmt.Errorf("creature item %d requires level %d", item.Template, def.MinimumLevel)
				}
				if slot == 33 {
					flags, err := equipmentSlotFlags(ctx, tx, role)
					if err != nil {
						return err
					}
					if !EquipmentSlotUnlocked(flags, slot) {
						return fmt.Errorf("creature appearance slot locked")
					}
				}
			}
			return nil
		}
		if err := check(from, m.ToSpace, m.ToSlot); err != nil {
			return err
		}
		if occupied {
			return check(to, m.FromSpace, m.FromSlot)
		}
		return nil
	}
	_, err := s.swapEquipmentSlots(ctx, role, m.FromSpace, m.FromSlot, m.ToSpace, m.ToSlot, m.FromID, m.ToID, validate)
	return err
}
