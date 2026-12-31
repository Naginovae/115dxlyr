package characters

import (
	"context"
	"fmt"
)

// UseCarnivalPet is for 490044386 alone. Handlers verify the selected
// template against the source's job category before entering this transaction.
func (s *Store) UseCarnivalPet(ctx context.Context, role int64, slot uint16, template uint32, name string, durability uint16) (Item, []BoosterGranted, error) {
	const box = 490044386
	used := Item{Slot: slot, Template: box}
	lo, hi, ok := StackableSlotRange("[booster selection]")
	b, err := EncodeName(name)
	if err != nil || len(b) == 0 || len(b) >= 30 || !ok || slot < lo || slot > hi || role <= 0 || template < 400991419 || template > 400991489 || !SupportedCreature(template, "[creature]") || creatureTemplates[template].name != name {
		return used, nil, fmt.Errorf("invalid carnival pet")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return used, nil, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity>0", role, slot, box).Scan(&used.Quantity); err != nil {
		return used, nil, err
	}
	used.Quantity--
	query := "UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=?"
	if used.Quantity == 0 {
		query = "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?"
	}
	if _, err = tx.ExecContext(ctx, query, role, slot, box); err != nil {
		return used, nil, err
	}
	var origin string
	if err = tx.QueryRowContext(ctx, "SELECT 'carnival-pet:' || hex(randomblob(16))").Scan(&origin); err != nil {
		return used, nil, err
	}
	if err = grantCreatureTx(ctx, tx, role, template, "[creature]", durability, origin); err != nil {
		return used, nil, err
	}
	grant := BoosterGranted{Template: template, Count: 1}
	if err = tx.QueryRowContext(ctx, "SELECT slot FROM items WHERE character_id=? AND space=? AND origin=?", role, CreatureSpace, origin).Scan(&grant.Slot); err != nil {
		return used, nil, err
	}
	if err = tx.Commit(); err != nil {
		return used, nil, err
	}
	return used, []BoosterGranted{grant}, nil
}
