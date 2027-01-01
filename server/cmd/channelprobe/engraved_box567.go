package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// Only use from the existing town C160 owner, after selecting the real
// source bag item 10429026. Old source requires two explicit template IDs,
// no avatar options, and exact 8-byte padding; no new semiraid wire guessed.
func openEngravedRewardBox567(store *characters.Store, role characters.Role, p []byte, rules *catalog.EngravedRules567) (characters.Item, []characters.BoosterGranted, error) {
	if store == nil || role.ID <= 0 || len(p) != 24 || binary.LittleEndian.Uint32(p[2:6]) != 1 || p[6] != 0 || p[7] != 0 {
		return characters.Item{}, nil, fmt.Errorf("invalid engraved box request")
	}
	for _, v := range p[16:] {
		if v != 0 {
			return characters.Item{}, nil, fmt.Errorf("invalid engraved box padding")
		}
	}
	slot := binary.LittleEndian.Uint16(p)
	lo, hi, ok := characters.StackableSlotRange("[booster selection]")
	if !ok || slot < lo || slot > hi {
		return characters.Item{}, nil, fmt.Errorf("invalid engraved box slot")
	}
	return store.OpenEngravedBox567(context.Background(), role.ID, slot, rules, [2]uint32{binary.LittleEndian.Uint32(p[8:12]), binary.LittleEndian.Uint32(p[12:16])})
}
