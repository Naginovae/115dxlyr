package characters

import (
	"context"
	"fmt"

	"dnflocal/internal/catalog"
)

// ClaimHistory567 delivers the original box, not a guessed inner item.
// A single receipt follows the account across characters and deletions.
// It commits together with the same stack placement used by AdminGrant.
func (s *Store) ClaimHistory567(ctx context.Context, role int64, product catalog.HistoryProduct567) (Item, bool, error) {
	var empty Item
	if role <= 0 || !product.Grantable567() {
		return empty, false, fmt.Errorf("invalid historical item claim")
	}
	lo, hi, ok := StackableSlotRange(product.Kind)
	if !ok {
		return empty, false, fmt.Errorf("unknown historical item page")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS history_claims_567(
		account TEXT NOT NULL, template INTEGER NOT NULL, role INTEGER NOT NULL,
		commodity INTEGER NOT NULL, claimed_at INTEGER NOT NULL,
		PRIMARY KEY(account,template))`); err != nil {
		return empty, false, err
	}
	// Reserve first so two simultaneous requests cannot both read "unclaimed".
	res, err := tx.ExecContext(ctx, `INSERT INTO history_claims_567(account,template,role,commodity,claimed_at)
		SELECT account,?,id,?,unixepoch() FROM characters
		WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'
		ON CONFLICT(account,template) DO NOTHING`, product.ItemID, product.CommodityID, role)
	if err != nil {
		return empty, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return empty, false, err
	}
	if n == 0 {
		_, err = accountForCera(ctx, tx, role)
		return empty, false, err
	}
	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return empty, false, err
	}
	row, err := placeStackable(ctx, tx, role, product.ItemID, product.Count, product.StackLimit, lo, hi, used)
	if err != nil {
		return empty, false, err
	}
	if err = tx.Commit(); err != nil {
		return empty, false, err
	}
	return row, true, nil
}
