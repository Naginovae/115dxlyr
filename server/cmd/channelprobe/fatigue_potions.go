package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"errors"
	"fmt"
	"time"
)

func useFatiguePotion55(s *characters.Store, role int64, p []byte, c catalog.FatiguePotions, dungeon bool, supplements ...catalog.FatiguePotions) ([]entryPacket, uint16, uint16, error) {
	return useFatiguePotion55Once(s, role, p, c, dungeon, time.Now(), "", nil, supplements...)
}
func useFatiguePotion55Once(s *characters.Store, role int64, p []byte, c catalog.FatiguePotions, dungeon bool, now time.Time, key string, identity []byte, supplements ...catalog.FatiguePotions) ([]entryPacket, uint16, uint16, error) {
	slot, e := gamewire.DecodeFatigueAction55(p)
	if e != nil {
		return nil, 0, 0, e
	}
	ctx := context.Background()
	if item, u, l, found, err := s.LookupFatiguePotionReplay567(ctx, role, key, identity); err != nil {
		return nil, 0, 0, err
	} else if found {
		return fatiguePotionPackets567(slot, item, u, l), u, l, nil
	}
	items, e := s.Items(ctx, role)
	if e != nil {
		return nil, 0, 0, e
	}
	var id uint32
	for _, item := range items {
		if item.Space == 0 && item.Slot == slot {
			id = item.Template
			break
		}
	}
	rule, ok := c.Items[id]
	// Supplemental event catalog takes precedence for its own item, not the
	// entire primary registry. A single exchange potion must never hide the
	// independently verified shop and December fatigue medicines.
	for _, supplemental := range supplements {
		if v, found := supplemental.Items[id]; found {
			rule, ok = v, true
			break
		}
	}
	if !ok && c.Resolve != nil {
		rule, ok = c.Resolve(id)
	}
	if !ok {
		rule, ok = sourceFatiguePotion(id)
	}
	if !ok {
		return nil, 0, 0, fmt.Errorf("item %d has no verified fatigue potion rule", id)
	}
	if permanentItems && !rule.DailyDelete {
		// The store re-parses the source cells to enforce daily limits and
		// cooldowns. Drop only lifetime tags from this request's copy.
		rule.Source.Cells = pvf.PermanentItemTokens(rule.Source.Cells)
		rule.Expires = ""
	}
	item, used, limit, e := s.UseFatiguePotionOnce(ctx, role, slot, rule, dungeon, now, key, identity)
	if errors.Is(e, characters.ErrFatigueReplay) {
		current, u, l, found, err := s.LookupFatiguePotionReplay567(ctx, role, key, identity)
		if err != nil || !found {
			return nil, 0, 0, fmt.Errorf("fatigue committed replay unavailable: %v", err)
		}
		return fatiguePotionPackets567(slot, current, u, l), u, l, nil
	}
	if e != nil {
		return nil, 0, 0, e
	}
	return fatiguePotionPackets567(slot, item, used, limit), used, limit, nil
}
func fatiguePotionPackets567(slot uint16, item characters.Item, used, limit uint16) []entryPacket {
	row := gamewire.StoredItemRecord(item)
	if item.Template == 0 || item.ID == 0 && item.Quantity == 0 {
		row = gamewire.EmptyItemRecord(slot)
	}
	// CMD507 success first consumes one native item; then absolute quantity and
	// fatigue notifications reconcile it without subtracting twice.
	return []entryPacket{
		{"fatigue_potion_used", 1, 507, gamewire.FatiguePotionUsed55(slot)},
		{"fatigue_potion_inventory", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)},
		{"fatigue_potion_recovered", 0, 36, gamewire.FatigueState(used, limit)},
	}
}

// Resolve an unregistered fatigue medicine only from its full source item
// script; a lightweight name-index row or client-claimed amount is not enough.
func sourceFatiguePotion(id uint32) (catalog.FatiguePotion, bool) {
	if id == 0 || itemByTemplate == nil {
		return catalog.FatiguePotion{}, false
	}
	item, ok := itemByTemplate(id)
	if !ok || !item.Stackable || item.ID != id || len(item.Source.Cells) == 0 {
		return catalog.FatiguePotion{}, false
	}
	rule, err := catalog.ParseFatiguePotion(id, item.Source)
	return rule, err == nil
}
