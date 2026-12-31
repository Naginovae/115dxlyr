package catalog

import (
	"fmt"
	"slices"
	"strings"
)

// Called during catalog initialization, before any connection can read the
// equipment lookup. Cache the actual definitions because the temporary event
// archive closes after startup.
func (l *PVFEquipmentLookup) RegisterChampionshipAvatars567(items map[uint32]Item) error {
	if len(items) != 42 {
		return fmt.Errorf("incomplete championship avatar catalog: %d", len(items))
	}
	for id, it := range items {
		if id != it.ID || it.Stackable || !strings.HasSuffix(it.Kind, " avatar]") || !strings.HasSuffix(it.Source.Path, fmt.Sprintf("/chn_%d.equ", id)) {
			return fmt.Errorf("invalid championship avatar %d", id)
		}
		if old, ok := l.Item(id); ok && old.Source.SHA256 != it.Source.SHA256 {
			return fmt.Errorf("conflicting championship avatar %d", id)
		}
	}
	for id, it := range items {
		l.paths[id] = it.Source.Path
		l.cache[id] = pvfEquipmentCacheEntry{item: it, done: true, ok: true}
	}
	return nil
}

// Slot order from 56.7.15 live/event/chn/2026/1210_aradchampionship/itemshop/
// fighting_tournament.shp, SHA256 b4527b5e1edc4a8f968f0a9e112b09dd69094cffda39e245aecf4a68f0aa8a8e.
// This .shp is outside the runtime overlay. The overlay contains all twelve
// .stk files, including their actual prices and integrated purchase limits.
var championshipItems567 = [...]uint32{
	490044510, 490044746, 490044747, 490044748, 490044749, 490044750,
	490044751, 490044752, 490044753, 490044754, 490044776, 490044777,
}

const (
	ChampionshipShop567   = 400001624
	ChampionshipNPC567    = 400001755
	ChampionshipTicket567 = 490044510
)

// Retain the exchange costs in the original catalog and remove only the
// already validated purchase suffix from the opening rule. In particular,
// opening one of these boxes never spends a second batch of tickets.
func (t *UpgradeTicketCatalog) championshipBox567(it Item) (Item, error) {
	reward := map[uint32]uint32{490044753: 821, 490044754: 490700411, 490044776: 490044755, 490044777: 490044756}[it.ID]
	child, ok := t.StackableDef(reward)
	c := it.Source.Cells
	n := len(c) - 9
	if reward == 0 || !ok || n < 0 || c[n].Text != "[need material]" || c[n+3].Text != "[/need material]" || c[n+4].Text != "[purchase limit]" || c[n+8].Text != "[/purchase limit]" {
		return Item{}, fmt.Errorf("unexpected championship box %d", it.ID)
	}
	c = slices.Clone(c[:n])
	if it.ID == 490044753 {
		// 821 is the stackable Skill Style Plus voucher in [etc], not a
		// premium service. Validate that exact script before projecting it.
		if child.Source.Path != "stackable/cash/skilltree_plusitem.stk" || child.Kind != "[etc]" || !roadInts(section(c, "[cera]"), 1, 821, 1000, 1) {
			return Item{}, fmt.Errorf("unexpected skill style voucher")
		}
		for i := range c {
			switch c[i].Text {
			case "[cera]":
				c[i].Text = "[etc]"
			case "[/cera]":
				c[i].Text = "[/etc]"
			}
		}
	}
	it.Source.Cells = c
	groups, err := ActivityBoosterGroups(it.Source)
	if err != nil || len(groups) != 1 || len(groups[0]) != 1 || groups[0][0] != (BoosterEntry{Template: reward, Weight: 1000, Count: 1}) {
		return Item{}, fmt.Errorf("unexpected championship reward %d: %v", it.ID, err)
	}
	return it, nil
}

func (t *UpgradeTicketCatalog) ChampionshipOffer567(slot, id uint32) (ShopItem, uint32, error) {
	var offer ShopItem
	if int64(slot) >= int64(len(championshipItems567)) || championshipItems567[slot] != id {
		return offer, 0, fmt.Errorf("invalid championship slot %d item %d", slot, id)
	}
	it, ok := t.StackableDef(id)
	if !ok || !it.Stackable || it.MinimumLevel < 1 {
		return offer, 0, fmt.Errorf("missing championship definition %d", id)
	}
	cost, err := ShopMaterialCost(it.Source)
	if err != nil {
		return offer, 0, err
	}
	price := section(it.Source.Cells, "[price]")
	limit := section(it.Source.Cells, "[purchase limit]")
	offer = ShopItem{Slot: slot, Template: id, MinimumLevel: it.MinimumLevel, Stackable: true, StackLimit: it.StackLimit, Kind: it.Kind, PurchaseMaterials: cost}
	if id == ChampionshipTicket567 {
		if it.Kind != "[material]" || len(price) != 1 || price[0].Type != 0 || price[0].Value != 100000 || len(cost) != 0 || len(limit) != 0 {
			return ShopItem{}, 0, fmt.Errorf("unexpected championship ticket price")
		}
		offer.Price = uint32(price[0].Value)
		return offer, 0, nil
	}
	if len(price) != 0 || len(cost) != 1 || cost[0].Template != ChampionshipTicket567 || len(limit) != 3 || limit[0].Text != "integration" || limit[1].Text != "accumulate" || limit[2].Type != 0 || limit[2].Value <= 0 {
		return ShopItem{}, 0, fmt.Errorf("invalid championship exchange %d", id)
	}
	return offer, uint32(limit[2].Value), nil
}
