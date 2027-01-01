package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed blackfang567.json
var blackfangRulesJSON567 []byte

type blackfangRecipe567 struct {
	Output uint32
	Costs  map[uint32]uint32
}
type blackfangTicket567 struct {
	SHA256  string
	Recipes map[uint32]blackfangRecipe567
}
type blackfangCatalog567 struct {
	PVF     string `json:"pvf_sha256"`
	Tickets map[uint32]blackfangTicket567
}

func loadBlackfang567() (blackfangCatalog567, error) {
	var c blackfangCatalog567
	e := json.Unmarshal(blackfangRulesJSON567, &c)
	if e != nil {
		return c, e
	}
	if len(c.Tickets) != 48 {
		return c, fmt.Errorf("incomplete current black fang recipes")
	}
	return c, nil
}
func (c blackfangCatalog567) apply(ctx context.Context, s *characters.Store, role characters.Role, key string, b []byte, a *armoryCatalog, tickets *catalog.UpgradeTicketCatalog, vault bool) (characters.ProgressOutcome567, error) {
	empty := characters.ProgressOutcome567{}
	r, e := characters.ParseProgress567(271, b)
	if e != nil || role.Level < 115 || a == nil || tickets == nil {
		return empty, fmt.Errorf("invalid black fang request")
	}
	ticket, ok := c.Tickets[r.Ticket]
	if !ok {
		return empty, fmt.Errorf("unknown black fang ticket")
	}
	rec, ok := ticket.Recipes[r.Target]
	if !ok {
		return empty, fmt.Errorf("unsupported target for black fang ticket")
	}
	def, ok := tickets.StackableDef(r.Ticket)
	lo, hi, rangeOK := characters.StackableSlotRange(def.Kind)
	if !ok || !rangeOK || r.TicketSlot < lo || r.TicketSlot > hi {
		return empty, fmt.Errorf("black fang ticket wrong bag page")
	}
	group := characters.ProgressGroup567{Upgrades: map[uint32]uint32{r.Target: rec.Output}, Materials: map[uint32]uint32{}, Gold: rec.Costs[0]}
	for id, q := range rec.Costs {
		if id != 0 {
			group.Materials[id] = q
		}
	}
	return s.ChangeProgress567(ctx, role.ID, key, b, r, group, ticket.SHA256, 0, vault, func(it characters.Item, target uint32) error {
		old, ok := a.equipment.Item(it.Template)
		next, valid := a.equipment.Item(target)
		slot := characters.BodySlots[old.Kind]
		set := armoryValue(old, "[part set index]")
		if !ok || !valid || slot < 19 || slot > 21 || old.Kind != next.Kind || old.MinimumLevel != 115 || next.MinimumLevel != 115 || armoryValue(old, "[rarity]") != 8 || armoryValue(next, "[rarity]") != 8 || set < 16201 || set > 16212 || armoryValue(next, "[part set index]") != set || !a.ordinary[it.Template] || a.ordinary[target] || a.baseSet[target] != 0 || !a.holy[target] || !a.holy[it.Template] {
			return fmt.Errorf("black fang source/target definition mismatch")
		}
		return nil
	})
}
