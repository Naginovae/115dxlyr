package characters

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"time"
)

// The native 10417785 box draws one of the not-yet-owned oath templates,
// then its alternative material once all twelve are owned. Check the
// persisted role's complete private inventory inside the same transaction
// as consuming the box. This includes personal vaults and worn items; other
// characters, account storage and unclaimed mail are not this role's items.
func (s *Store) UseOathBooster567(ctx context.Context, role int64, slot uint16, pool []BoosterReward, alt BoosterReward) (Item, []BoosterGranted, error) {
	var empty Item
	const box = uint32(10417785)
	lo, hi, ok := StackableSlotRange("[booster]")
	if role <= 0 || !ok || slot < lo || slot > hi || len(pool) != 12 || !alt.Stackable || alt.Template != 10419540 || alt.Count != 1 {
		return empty, nil, fmt.Errorf("invalid oath booster transaction")
	}
	seen := map[uint32]bool{}
	for _, r := range pool {
		if r.Template == 0 || r.Template == box || r.Count != 1 || r.Stackable || r.Avatar || r.CreatureKind != "" || seen[r.Template] {
			return empty, nil, fmt.Errorf("invalid oath pool reward")
		}
		seen[r.Template] = true
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return empty, nil, e
	}
	defer tx.Rollback()
	used, e := consumeMedicine(ctx, tx, role, slot, box)
	if e != nil {
		return empty, nil, e
	}
	var remain []BoosterReward
	for _, r := range pool {
		var owned bool
		e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space<>254 AND template=?)", role, r.Template).Scan(&owned)
		if e != nil {
			return empty, nil, e
		}
		if !owned {
			remain = append(remain, r)
		}
	}
	slots, e := usedBagSlots(ctx, tx, role)
	if e != nil {
		return empty, nil, e
	}
	var newItem Item
	if len(remain) == 0 {
		newItem, e = placeStackable(ctx, tx, role, alt.Template, alt.Count, alt.StackLimit, alt.SlotMin, alt.SlotMax, slots)
	} else {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(remain))))
		if err != nil {
			return empty, nil, err
		}
		r := remain[n.Int64()]
		newItem, e = placeEquipment(ctx, tx, role, r.Template, r.Durability, fmt.Sprintf("oath-box:%d:%d", role, time.Now().UnixNano()), slots)
	}
	if e != nil {
		return empty, nil, e
	}
	if e = tx.Commit(); e != nil {
		return empty, nil, e
	}
	return used, []BoosterGranted{{Template: newItem.Template, Count: 1, Slot: newItem.Slot}}, nil
}
