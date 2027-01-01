package characters

import (
	"context"
	"database/sql"
	"fmt"
)

const SlotAuraAppearance byte = 8
const AuraAppearanceVoucher567 uint32 = 490700411

// UnlockAuraAppearance567 atomically consumes the native CN window voucher and
// sets the persisted appearance bit. Existing migrated unlocks are idempotent.
// The legacy voucher is a permanent [material], stack limit one, level one.
func (s *Store) UnlockAuraAppearance567(ctx context.Context, role int64, source int16) (uint16, bool, error) {
	if source < -1 {
		return 0, false, fmt.Errorf("invalid aura voucher source")
	}
	if err := s.OpenGameplay(ctx); err != nil {
		return 0, false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	flags, err := equipmentSlotFlags(ctx, tx, role)
	if err != nil {
		return 0, false, err
	}
	if flags&SlotAuraAppearance != 0 {
		return 0, false, tx.Commit()
	}
	var slot uint16
	var quantity uint32
	err = tx.QueryRowContext(ctx, `SELECT slot,quantity FROM stackable_items WHERE character_id=? AND template=? AND slot>=3 AND (?<=0 OR slot=?) AND quantity>0 ORDER BY slot LIMIT 1`, role, AuraAppearanceVoucher567, source, source).Scan(&slot, &quantity)
	if err == sql.ErrNoRows {
		return 0, false, fmt.Errorf("owned aura voucher missing")
	}
	if err != nil {
		return 0, false, err
	}
	if quantity != 1 {
		return 0, false, fmt.Errorf("invalid native aura voucher stack")
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=1`, role, slot, AuraAppearanceVoucher567)
	if err != nil {
		return 0, false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return 0, false, fmt.Errorf("aura voucher changed")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO character_equipment_slots(character_id,flags) VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET flags=character_equipment_slots.flags|excluded.flags`, role, SlotAuraAppearance)
	if err != nil {
		return 0, false, err
	}
	if err = tx.Commit(); err != nil {
		return 0, false, err
	}
	return slot, true, nil
}
