package catalog

import (
	"encoding/binary"
	"fmt"
)

// Only explicit tradeable, non-expiring stackables may cross characters in
// this first native guild-cargo slice. Bound/timed items have no safe native
// instance transfer representation in the current Go inventory.
func GuildCargoStackable(item Item) (uint32, error) {
	if !item.Stackable || item.ID <= 1 {
		return 0, fmt.Errorf("not a stackable cargo item")
	}
	if _, e := ProjectBoxItem(item.ID, item.Source, true); e != nil {
		return 0, e
	}
	a := section(item.Source.Cells, "[attach type]")
	if len(a) != 1 || a[0].Text != "[free]" {
		return 0, fmt.Errorf("not explicitly tradeable: %+v", a)
	}
	return EffectiveStackLimit(item.StackLimit), nil
}

// Cross-character warehouse transfer is narrower than account vault storage:
// only explicitly free untimed equipment with no author restrictions or
// observed bind/security lock. Existing imprint/bind states fail closed.
func GuildCargoEquipment567(item Item, raw []byte) bool {
	if item.Stackable || item.ID <= 1 || len(raw) != 212 || binary.LittleEndian.Uint32(raw[2:]) != item.ID || raw[13] != 0 || raw[96] != 0 || raw[109] != 0 || binary.LittleEndian.Uint32(raw[56:]) != 0 || binary.LittleEndian.Uint32(raw[208:]) != 0 {
		return false
	}
	a := section(item.Source.Cells, "[attach type]")
	if len(a) != 1 || a[0].Type != 6 || a[0].Text != "[free]" || len(section(item.Source.Cells, "[trade limit]")) != 0 {
		return false
	}
	for _, t := range item.Source.Cells {
		if t.Type == 3 && (t.Text == "[cannot store]" || t.Text == "[cannot put in cargo]" || t.Text == "[expiration date]" || t.Text == "[period]") {
			return false
		}
	}
	return true
}

func (r *GuildProgressRules) GuildCargoEquipmentRarity567(item Item) bool {
	if r == nil {
		return false
	}
	rarity := section(item.Source.Cells, "[rarity]")
	if len(rarity) != 1 || rarity[0].Type != 0 || rarity[0].Value < 0 || int(rarity[0].Value) >= len(r.CargoBlockedRarity) {
		return false
	}
	return !r.CargoBlockedRarity[rarity[0].Value]
}
