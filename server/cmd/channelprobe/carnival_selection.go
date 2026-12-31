package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

const carnivalOutfitBox = 490044378
const carnivalChangeBox = 490044383

// The newer event also has an 18th profession. Read all eight pieces from
// each new selection row, keeping the base avatar table's option checks.
func bindCarnivalOutfit(c catalog.AvatarBoxes, tickets *catalog.UpgradeTicketCatalog) error {
	box, ok := tickets.StackableDef(carnivalOutfitBox)
	if !ok || box.Kind != "[booster selection]" || box.MinimumLevel != 1 || c.Boxes == nil || !c.Source.PermanentItems {
		return fmt.Errorf("missing DNFU avatar selection")
	}
	plan, err := parseSingleSelection(box.Source)
	if err != nil {
		return fmt.Errorf("DNFU outfit: %w", err)
	}
	if plan.mode != 0 || len(plan.groups) != 18 {
		return fmt.Errorf("invalid DNFU outfit choices")
	}
	for i, g := range plan.groups {
		if g.Group != "[avatar]" || int(g.Category) != i || g.Subcategory != 0 || len(g.Rows) != 8 {
			return fmt.Errorf("invalid DNFU avatar category %d", i)
		}
		for _, row := range g.Rows {
			item, ok := c.Items[uint32(row[0])]
			if !ok || len(item.Options) == 0 || row[1] != 1 || row[2] != 3 || row[3] != 0 {
				return fmt.Errorf("unverified DNFU avatar %d", row[0])
			}
		}
	}
	c.Boxes[box.ID] = catalog.AvatarBox{MinimumLevel: uint32(box.MinimumLevel), Source: box.Source, Categories: plan.groups}
	return nil
}

// Both alternatives are in the event export, beyond the older items.db.
func openCarnivalChange(store *characters.Store, role characters.Role, p []byte, tickets *catalog.UpgradeTicketCatalog) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if store == nil || tickets == nil || !tickets.Source.PermanentItems || len(p) != 16 || binary.LittleEndian.Uint32(p[2:]) != 1 {
		return empty, nil, fmt.Errorf("invalid DNFU selection request")
	}
	slot := binary.LittleEndian.Uint16(p)
	lo, hi, ok := characters.StackableSlotRange("[booster selection]")
	box, found := tickets.StackableDef(carnivalChangeBox)
	if !ok || slot < lo || slot > hi || !found || int32(role.Level) < box.MinimumLevel || box.Kind != "[booster selection]" {
		return empty, nil, fmt.Errorf("invalid DNFU selection item or location")
	}
	plan, err := parseSingleSelection(box.Source)
	if err != nil || plan.mode != 1 || len(plan.groups) != 1 || plan.groups[0].Group != "[stackable]" || len(plan.groups[0].Rows) != 2 {
		return empty, nil, fmt.Errorf("invalid DNFU voucher choices")
	}
	group, indices, err := plan.choices(p)
	if err != nil {
		return empty, nil, err
	}
	row := plan.groups[group].Rows[indices[0]]
	if row[1] != 1 || row[0] != 490044384+int32(indices[0]) {
		return empty, nil, fmt.Errorf("invalid DNFU voucher")
	}
	reward, err := storeBoosterReward(tickets, box.ID, catalog.BoosterEntry{Template: uint32(row[0]), Count: 1})
	if err != nil {
		return empty, nil, err
	}
	return store.UseBooster(context.Background(), characters.BoosterUse{Role: role.ID, Slot: slot, Template: box.ID, Count: 1, Rewards: []characters.BoosterReward{reward}})
}
