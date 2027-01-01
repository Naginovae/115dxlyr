package characters

import (
	"context"
	"database/sql"
	"fmt"
)

// CN [slot expansion] indexes are zero-based. Earring uses bit 4, not
// bit 2. The two intervening bits are unrelated to these three quests.
const (
	SlotSupport            byte = 0x01
	SlotMagicStone         byte = 0x02
	SlotEarring            byte = 0x10
	SlotCreatureAppearance byte = 0x20
)

const equipmentSlotsSchema = `CREATE TABLE IF NOT EXISTS character_equipment_slots(
	character_id INTEGER PRIMARY KEY,
	flags INTEGER NOT NULL CHECK(flags BETWEEN 0 AND 255))`

// UnlockEquipmentSlotTx belongs in the same transaction as the quest
// receipt, materials and completion. OR keeps retries and order independent.
func UnlockEquipmentSlotTx(ctx context.Context, tx *sql.Tx, role int64, expansion int) error {
	bits := [...]byte{SlotSupport, SlotMagicStone, SlotEarring}
	if tx == nil || role <= 0 || expansion < 0 || expansion >= len(bits) {
		return fmt.Errorf("invalid equipment slot expansion %d for role %d", expansion, role)
	}
	if _, err := tx.ExecContext(ctx, equipmentSlotsSchema); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO character_equipment_slots(character_id,flags)
		SELECT id,? FROM characters WHERE id=? AND account='local-stage1'
		ON CONFLICT(character_id) DO UPDATE SET flags=character_equipment_slots.flags | excluded.flags`,
		bits[expansion], role)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("equipment slot owner %d missing", role)
	}
	return nil
}

func (s *Store) EquipmentSlotFlags(ctx context.Context, role int64) (byte, error) {
	return equipmentSlotFlags(ctx, s.db, role)
}

func equipmentSlotFlags(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, role int64) (byte, error) {
	if _, err := db.ExecContext(ctx, equipmentSlotsSchema); err != nil {
		return 0, err
	}
	var flags byte
	err := db.QueryRowContext(ctx, `SELECT coalesce(s.flags,0) FROM characters c
		LEFT JOIN character_equipment_slots s ON c.id=s.character_id
		WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&flags)
	return flags, err
}

func equipmentSlotBit(slot uint16) byte {
	switch slot {
	case 11:
		return SlotAuraAppearance
	case 22:
		return SlotSupport
	case 23:
		return SlotMagicStone
	case 25:
		return SlotEarring
	case 33:
		return SlotCreatureAppearance
	default:
		return 0
	}
}

// EquipmentSlotUnlocked only gates quest-locked body slots. Other slots
// still use their own type, level and appearance checks.
func EquipmentSlotUnlocked(flags byte, slot uint16) bool {
	bit := equipmentSlotBit(slot)
	return bit == 0 || flags&bit != 0
}

// SwapEquipmentSlotsCN gates each body slot that will receive an item.
// Taking off legacy equipment is allowed, but swapping it for an item
// already occupying a supposedly empty bag slot still requires the unlock.
func (s *Store) SwapEquipmentSlotsCN(ctx context.Context, role int64, fromSpace byte, fromSlot uint16, toSpace byte, toSlot uint16, sourceTemplate, destinationTemplate uint32, previews ...EquipmentPreview) (EquipmentSwapResult, error) {
	if CreatureAddress(fromSpace, fromSlot) || CreatureAddress(toSpace, toSlot) {
		return EquipmentSwapResult{}, fmt.Errorf("creature exchange requires a creature validation")
	}
	validate := func(tx *sql.Tx, _, _ Item, occupied bool) error {
		var required byte
		if toSpace == 3 {
			required = equipmentSlotBit(toSlot)
		}
		if occupied && fromSpace == 3 {
			required |= equipmentSlotBit(fromSlot)
		}
		if required == 0 {
			return nil
		}
		flags, err := equipmentSlotFlags(ctx, tx, role)
		if err != nil {
			return err
		}
		if flags&required != required {
			return fmt.Errorf("equipment slot is locked for role %d (missing flags %#x)", role, required&^flags)
		}
		return nil
	}
	return s.swapEquipmentSlots(ctx, role, fromSpace, fromSlot, toSpace, toSlot, sourceTemplate, destinationTemplate, validate, previews...)
}
