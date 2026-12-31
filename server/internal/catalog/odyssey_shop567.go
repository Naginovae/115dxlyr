package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

const (
	OdysseyShopID567  = 100001019
	OdysseyShopNPC567 = 100003035
	OdysseyGold567    = 10418035
	OdysseySilver567  = 10418036
	OdysseyStamina567 = 10419343
)

type OdysseyOffer567 struct {
	Template, Units, Limit, StackLimit uint32
	MinimumLevel                       int32
	Kind                               string
	Cost                               QuestMaterial
}

type OdysseyShop567 struct {
	rows map[uint32]OdysseyOffer567
}

func (s OdysseyShop567) Offer(slot, item uint32) (OdysseyOffer567, bool) {
	o, ok := s.rows[slot]
	return o, ok && item == o.Template
}

// Prices are bound to rows, not templates. In particular, two rows for the
// same potion accept different coins and can deliver different quantities.
// Only the refund tab lacks row costs and falls back to the unopened box
// specified by the jar's own [need material].
func LoadOdysseyShop567(a *pvf.Archive, shops Shops) (OdysseyShop567, error) {
	var empty OdysseyShop567
	shop, ok := shops.Shops[OdysseyShopID567]
	if a == nil || !ok || shop.NPC != OdysseyShopNPC567 || shop.Kind != "[etc shop]" ||
		a.Snapshot().Checksum != shops.Source.Checksum || !strings.EqualFold(shop.Path, "itemshop/100001019_aradodyssey.shp") {
		return empty, fmt.Errorf("Odyssey shop source mismatch")
	}
	s, err := ResolveScript(a, shop.Path)
	if err != nil {
		return empty, err
	}
	if !roadInts(section(s.Cells, "[NPC]"), OdysseyShopNPC567) || !hasSection(s.Cells, "[ignore verification of the area]") ||
		!roadInts(section(s.Cells, "[show inventory item on itemshop]"), OdysseySilver567, OdysseyGold567) {
		return empty, fmt.Errorf("unexpected Odyssey shop or currency")
	}
	tabs, err := textBlocks(s.Cells, "tab")
	if err != nil || len(tabs) != 2 {
		return empty, fmt.Errorf("invalid Odyssey shop tabs")
	}
	rules := OdysseyShop567{rows: make(map[uint32]OdysseyOffer567)}
	for tab, cells := range tabs {
		rows, err := textBlocks(cells, "item")
		if err != nil || tab == 0 && len(rows) != 12 || tab == 1 && len(rows) != 4 {
			return empty, fmt.Errorf("invalid Odyssey tab %d", tab)
		}
		for _, row := range rows {
			index := section(row, "[index]")
			if len(row) == 0 || row[0].Type != 0 || row[0].Value < 0 || len(index) != 1 || index[0].Type != 0 || index[0].Value <= 0 {
				return empty, fmt.Errorf("invalid Odyssey row")
			}
			slot, id := uint32(row[0].Value), uint32(index[0].Value)
			it, err := shops.Item(shop.ID, shop.NPC, slot, id)
			if _, duplicate := rules.rows[slot]; duplicate || err != nil || !it.Stackable || it.MinimumLevel < 1 || it.Price != 0 {
				return empty, fmt.Errorf("invalid Odyssey item %d slot %d", id, slot)
			}
			def, err := ResolveScript(a, it.Script)
			if err != nil {
				return empty, err
			}
			o := OdysseyOffer567{Template: id, Units: 1, Kind: it.Kind, StackLimit: it.StackLimit, MinimumLevel: it.MinimumLevel}
			if units, present, err := upgradeSection(row, "[purchase amount]"); err != nil || present {
				if err != nil || len(units) != 1 || units[0].Type != 0 || units[0].Value < 1 {
					return empty, fmt.Errorf("invalid Odyssey amount slot %d", slot)
				}
				o.Units = uint32(units[0].Value)
			}
			cost, err := ShopMaterialCost(Script{Cells: row})
			if tab == 1 && err == nil && !hasSection(row, "[need material]") {
				cost, err = ShopMaterialCost(def)
			}
			if err != nil || len(cost) != 1 {
				return empty, fmt.Errorf("invalid Odyssey price slot %d", slot)
			}
			o.Cost = cost[0]
			if tab == 0 {
				if o.Cost.Template != OdysseySilver567 && o.Cost.Template != OdysseyGold567 {
					return empty, fmt.Errorf("invalid Odyssey coin slot %d", slot)
				}
			} else {
				box, ok := rules.rows[slot-13]
				if !ok || o.Cost.Template != box.Template || o.Cost.Amount != 1 || o.Units != 1 || o.Kind != "[booster]" ||
					!roadInts(section(def.Cells, "[etc]"), 1, int32(box.Cost.Template), 10000, int32(box.Cost.Amount)) {
					return empty, fmt.Errorf("mismatched Odyssey refund slot %d", slot)
				}
			}
			limit := section(def.Cells, "[purchase limit]")
			if id == OdysseyStamina567 {
				if len(limit) != 3 || limit[0].Text != "character" || limit[1].Text != "accumulate" ||
					limit[2].Type != 0 || limit[2].Value <= 0 || o.Units != 1 {
					return empty, fmt.Errorf("invalid Odyssey stamina limit")
				}
				o.Limit = uint32(limit[2].Value)
			} else if len(limit) != 0 {
				return empty, fmt.Errorf("unsupported Odyssey limit for %d", id)
			}
			rules.rows[slot] = o
		}
	}
	return rules, nil
}

func (s OdysseyShop567) Len() int { return len(s.rows) }
