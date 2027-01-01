package main

import (
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"fmt"
)

func (m disjointMachine) exchangeExpert567(ctx context.Context, store *characters.Store, role characters.Role, key string, plain []byte, questSource string) (gamewire.ExpertDisjointRequest567, []characters.DisjointResult, error) {
	req, err := gamewire.DecodeExpertDisjoint567(plain)
	if err != nil {
		return req, nil, err
	}
	if req.Owner != uint16(role.ID) || m.rules == nil || m.armory == nil || m.stacks == nil {
		return req, nil, fmt.Errorf("unsupported personal disassembler")
	}
	key = "expert235:" + key
	if rows, found, err := store.LookupDisjoint(ctx, role.ID, key, plain); err != nil || found {
		return req, rows, err
	}
	before, err := store.ExpertJob(ctx, role.ID)
	if err != nil {
		return req, nil, err
	}
	state := before
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return req, nil, err
	}
	bag := map[uint16]characters.Item{}
	for _, i := range items {
		if i.Space == 0 && i.ID > 0 {
			bag[i.Slot] = i
		}
	}
	var sources []characters.Item
	var templates []uint32
	var grants []characters.DisjointGrant
	var exp, used uint32
	for _, slot := range req.Slots {
		it, ok := bag[slot]
		if !ok {
			return req, nil, fmt.Errorf("missing equipment")
		}
		def, ok := m.armory.equipment.Item(it.Template)
		if !ok {
			return req, nil, fmt.Errorf("missing equipment definition")
		}
		roll, err := m.rules.ExpertDisjoint567(def, it.State, state, nil)
		if err != nil {
			return req, nil, err
		}
		state.Endurance -= roll.Endurance
		used += roll.Endurance
		exp += roll.Experience
		for _, r := range roll.Rewards {
			d, ok := m.stacks.StackableDef(r.Template)
			if !ok || !d.Stackable {
				return req, nil, fmt.Errorf("unknown personal disjoint reward")
			}
			grants = append(grants, characters.DisjointGrant{Template: r.Template, Count: r.Count, Kind: d.Kind, StackLimit: d.StackLimit})
		}
		sources = append(sources, it)
		templates = append(templates, it.Template)
	}
	// The older native personal route registers owned equipment using the
	// same journal eligibility/maximum as the ordinary register operation.
	var credits []characters.ArmoryCredit
	index := map[uint32]int{}
	for _, id := range templates {
		if i, ok := index[id]; ok {
			credits[i].Count++
			continue
		}
		def, ok := m.armory.equipment.Item(id)
		if !ok {
			return req, nil, fmt.Errorf("missing armory source")
		}
		maximum, err := m.armory.limit(def)
		if err != nil {
			return req, nil, err
		}
		if maximum > 0 {
			index[id] = len(credits)
			credits = append(credits, characters.ArmoryCredit{Template: id, Count: 1, Maximum: maximum})
		}
	}
	if _, err = m.armory.snapshot(store, role.ID, items, m.names); err != nil {
		return req, nil, err
	}
	rows, _, err := store.DisjointEquipmentOnce(ctx, role.ID, key, plain, sources, grants, credits, characters.ExpertDisjointCommit567{Before: before, Experience: exp, Endurance: used, QuestSource: questSource})
	return req, rows, err
}

// Match the former self-repair implementation's owner-only town or cleared
// dungeon condition. Never permit an active fight, another player's tool, or
// a special/raid/training scene. C26 Delilah remains independently gated.
func expertDisjointAllowed567(s *tutorial.Session, role int64, req gamewire.ExpertDisjointRequest567, town, raid, transitioning bool) bool {
	if role <= 0 || role >= 65535 || req.Owner != uint16(role) || req.Space != 0 || len(req.Slots) == 0 || raid || transitioning {
		return false
	}
	if town {
		return s == nil || !s.Active
	}
	return s != nil && s.Role == role && s.Active && s.Loaded && s.Completed && s.Normal && !s.Training && !s.Raid && !s.Odyssey && !s.CinematicOnly && !s.PlayerDead()
}
