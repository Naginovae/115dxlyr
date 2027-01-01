package catalog

import (
	"dnflocal/internal/pvf"
	"encoding/json"
	"fmt"
)

// Scoped reward resolver. No global shop, box or item-use rules are enabled.
// Raw current source overlay supplies only the six genuinely absent definitions.
func ParadoxRewardLookup567(t *UpgradeTicketCatalog) (func(uint32) (Item, bool), error) {
	if t == nil || t.Source.Checksum != ParadoxSource567 {
		return nil, fmt.Errorf("wrong paradox reward source")
	}
	var raw map[uint32]Script
	if e := json.Unmarshal([]byte(paradoxLateRewardScripts567), &raw); e != nil || len(raw) != 6 {
		return nil, fmt.Errorf("invalid actual late prize source")
	}
	defs := map[uint32]Item{}
	for id, s := range raw {
		if id < 10428316 || id > 10428321 || s.Path == "" || len(s.SHA256) != 64 {
			return nil, fmt.Errorf("bad late prize identity")
		}
		kind := section(s.Cells, "[stackable type]")
		if len(kind) < 1 || kind[0].Type != 6 || kind[0].Text == "" {
			return nil, fmt.Errorf("bad late prize item kind")
		}
		def := Item{ID: id, Source: s, Kind: kind[0].Text, Stackable: true}
		if t.Source.PermanentItems {
			def.Source.Cells = pvf.PermanentItemTokens(def.Source.Cells)
		}
		if x := section(s.Cells, "[stack limit]"); len(x) == 1 && x[0].Type == 0 && x[0].Value > 0 {
			def.StackLimit = uint32(x[0].Value)
		}
		if x := section(s.Cells, "[minimum level]"); len(x) == 1 && x[0].Type == 0 && x[0].Value >= 0 {
			def.MinimumLevel = x[0].Value
		}
		defs[id] = def
	}
	return func(id uint32) (Item, bool) {
		if it, ok := t.StackableDef(id); ok {
			return it, true
		}
		it, ok := defs[id]
		return it, ok
	}, nil
}
