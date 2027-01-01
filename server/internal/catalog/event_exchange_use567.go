package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"slices"
)

// Single deterministic title box reward; the current 567 physical title
// definition is not inferred from the previous version's equipment list.
func (l *PVFEquipmentLookup) BindEventExchangeTitle567(r *EventExchangeRules567) error {
	if l == nil || r == nil {
		return fmt.Errorf("event title lookup unavailable")
	}
	it := r.Items[400331134]
	if it.Kind != "[title name]" || it.Source.SHA256 != eventExchangeSources567[400331134].SHA {
		return fmt.Errorf("invalid event title source")
	}
	if old, ok := l.Item(it.ID); ok && old.Source.SHA256 != it.Source.SHA256 {
		return fmt.Errorf("event title source conflicts")
	}
	l.paths[it.ID] = it.Source.Path
	l.cache[it.ID] = pvfEquipmentCacheEntry{item: it, done: true, ok: true}
	return nil
}
func (e *OrdinaryEnchant) BindEventExchangeOrbs567(r *EventExchangeRules567) error {
	if e == nil || r == nil {
		return fmt.Errorf("event enchant lookup unavailable")
	}
	staged := &OrdinaryEnchant{archive: e.archive, equipment: e.equipment, paths: e.paths, romeo567: map[uint32][]pvf.Token{}}
	for id, cells := range e.romeo567 {
		staged.romeo567[id] = cells
	}
	for _, id := range []uint32{490044509, 10407646} {
		it := r.Items[id]
		if it.Kind != "[material expert job]" {
			return fmt.Errorf("invalid primeval card")
		}
		staged.romeo567[id] = slices.Clone(it.Source.Cells)
		if _, err := staged.card(id); err != nil {
			return err
		}
	}
	for _, id := range []uint32{490044375, 490044376} {
		it := r.Items[id]
		if it.Kind != "[enchant waste]" {
			return fmt.Errorf("invalid primeval bead")
		}
		cells := EventExchangeUseScript567(it).Cells
		_, weighted := ordinarySectionTokens(cells, "[monster card id drop prob]")
		if weighted || len(section(cells, "[monster card id]")) != 1 {
			return fmt.Errorf("invalid fixed primeval card")
		}
		card, err := drawEnchantCard(cells, func(uint64) uint64 { return 0 })
		if err != nil {
			return err
		}
		c, err := staged.card(card)
		if err != nil {
			return err
		}
		if _, ok := c.tiers[0]; !ok {
			return fmt.Errorf("missing actual primeval card tier")
		}
		staged.romeo567[id] = slices.Clone(cells)
	}
	e.romeo567 = staged.romeo567
	return nil
}
func EventExchangeMedicine567(it Item) (ShopMedicine, error) {
	s := EventExchangeUseScript567(it)
	if it.ID == 490043860 || it.ID == 490044377 {
		return ParseShopMedicine(it.ID, s)
	}
	// Source contains a 12% temporary physical/magical attack bonus and
	// explicit dungeon-only use. CMD44 applies the actual local client script;
	// do not convert this modifier to an invented server-side attack amount.
	if it.ID == 490043861 && shopTag(s, "[stat change]", "%", 12, "physical attack bonus", "%", 12, "magical attack bonus") && shopTag(s, "[stat change duration]", 60000, "myself") && shopTag(s, "[cool time]", 60000) && shopTag(s, "[cooltime group]", 14) && shopTag(s, "[action usable place]", "[dungeon]", "[dont use assult]") && shopTag(s, "[minimum level]", 1) {
		return ShopMedicine{Template: it.ID, MinimumLevel: 1, CooldownMS: 60000, Group: 14}, nil
	}
	return ShopMedicine{}, ErrUnsupportedMedicine
}
func EventExchangeFatigue567(it Item) (FatiguePotion, error) {
	s := EventExchangeUseScript567(it)
	// Native expert-town product with no alternate use place, daily 3 uses,
	// 30 fatigue and exact 1000ms cooldown. Source purchase cost is not use cost.
	if it.ID == 490044371 && it.Kind == "[expert town potion]" && shopTag(s, "[action type]", "[add fatigue]", 30) && shopTag(s, "[total usable count]", 3) && shopTag(s, "[cool time]", 1000) && shopTag(s, "[minimum level]", 50) && shopTag(s, "[use action packet]", 1) && len(section(s.Cells, "[action usable place]")) == 0 {
		return FatiguePotion{Template: it.ID, Source: s, Amount: 30, DailyUses: 3, CooldownMS: 1000, MinimumLevel: 50, Village: true}, nil
	}
	return FatiguePotion{}, fmt.Errorf("unverified event fatigue potion")
}
