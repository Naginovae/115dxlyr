package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func miracleVillage(s *world.Session) bool {
	if s == nil || s.Catalog == nil || s.Transient {
		return false
	}
	area, ok := s.Catalog.Areas[catalog.AreaKey(s.Position.Town, s.Position.Area)]
	return ok && !area.SeriaReturnWarp
}

func isMiracleSelector(id uint32) bool {
	switch id {
	case 490041636, 490041640, 490041686, 490041700, 490041701, 490041702:
		return true
	}
	return false
}

// These fields apply only to the April exploration selectors. Keep the
// standard single-selection parser strict for every other package.
func miracleSelectionField(id uint32, key string, v []pvf.Token, seen map[string]bool) (bool, error) {
	valid := false
	switch key {
	case "[cool time]":
		valid = id >= 490041686 && len(v) == 1 && v[0].Type == 0 && v[0].Value == 100
	case "[ban tradable soul by disjoint]":
		valid = id == 490041686 && len(v) == 0
	case "[action usable place]":
		if id != 490041686 {
			return false, nil
		}
		// parseSelectionFor has already enforced a single place section.
		if len(v) == 1 && v[0].Type == 6 && v[0].Text == "[village]" {
			return true, nil
		}
		return false, fmt.Errorf("expected village-only miracle accessory selector")
	case "[set disjoint instance type]":
		// The hat has no selectable ability. Its slot is avatar-only and
		// the server disallows disjointing any avatar as ordinary equipment.
		valid = id == 490041636 && len(v) == 0
	case "[impossible contents]":
		valid = id == 490041636 && len(v) == 1 && v[0].Text == "gift"
	case "[/impossible contents]":
		valid = id == 490041636 && seen["[impossible contents]"] && len(v) == 0
	default:
		return false, nil
	}
	if !valid || seen[key] {
		return false, fmt.Errorf("invalid selector %d condition %s", id, key)
	}
	seen[key] = true
	return true, nil
}

func validateMiracleGroups(id uint32, plan singleSelection, seen map[string]bool) error {
	type shape struct {
		tag   string
		count int
		mode  int32
	}
	want := map[uint32]shape{
		490041636: {"[avatar]", 17, 0}, 490041640: {"[etc]", 1, 0},
		490041686: {"[stackable]", 12, 1}, 490041700: {"[equipment]", 2, 1},
		490041701: {"[equipment]", 2, 1}, 490041702: {"[equipment]", 1, 0},
	}[id]
	if len(plan.groups) != want.count || plan.mode != want.mode ||
		id >= 490041686 && !seen["[cool time]"] ||
		id == 490041636 && (!seen["[set disjoint instance type]"] || !seen["[/impossible contents]"]) ||
		id == 490041686 && (!seen["[ban tradable soul by disjoint]"] || !seen["[action usable place]"]) {
		return fmt.Errorf("incomplete exploration selector %d", id)
	}
	for i, g := range plan.groups {
		if g.Group != want.tag || int(g.Category) != i || g.Subcategory != 0 || plan.mode == 0 && len(g.Rows) != 1 || id == 490041686 && len(g.Rows) != 3 {
			return fmt.Errorf("unexpected selector category %d/%d", id, i)
		}
		for _, r := range g.Rows {
			if r[1] != 1 {
				return fmt.Errorf("unexpected selection quantity")
			}
		}
	}
	return nil
}

func (src selectionSource) openMiracleSelection(ctx context.Context, store *characters.Store, role characters.Role, id uint32, p []byte, village bool) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	box, ok := src.tickets.StackableDef(id)
	if !ok || !box.Stackable || box.ID != id || box.Kind != "[booster selection]" ||
		int32(role.Level) < box.MinimumLevel || id == 490041686 && !village ||
		box.Source.Path != fmt.Sprintf("stackable/490041001/chn_%d.stk", id) {
		return empty, nil, fmt.Errorf("invalid miracle selection item, location or level")
	}
	if err := src.check(ctx, box); err != nil {
		return empty, nil, err
	}
	plan, err := parseSelectionFor(box.Source, id)
	if err != nil {
		return empty, nil, err
	}
	group, rows, err := plan.choices(p)
	if err != nil {
		return empty, nil, err
	}
	if len(rows) != 1 {
		return empty, nil, fmt.Errorf("expected one miracle choice")
	}
	row := rows[0]
	item := uint32(plan.groups[group].Rows[row][0])
	// For the title and accessories, the original category labels are
	// [etc] and [stackable] even though their IDs belong to equipment.lst.
	def, ok := src.equipment.Item(item)
	if !ok || def.ID != item || def.Stackable {
		return empty, nil, fmt.Errorf("missing miracle equipment %d", item)
	}
	switch id {
	case 490041636:
		ok = def.Kind == "[hat avatar]"
	case 490041640:
		ok = def.Kind == "[title name]" && item == 400330861
		plan.groups[group].Group = "[equipment]"
	case 490041686:
		ok = def.Kind == [3]string{"[amulet]", "[wrist]", "[ring]"}[row] && def.MinimumLevel == 115
	default:
		ok = def.Kind == [3]string{"[artifact red]", "[artifact blue]", "[artifact green]"}[id-490041700] && characters.SupportedCreature(item, def.Kind)
	}
	if !ok {
		return empty, nil, fmt.Errorf("wrong exploration reward kind %s", def.Kind)
	}
	slot := binary.LittleEndian.Uint16(p)
	if id >= 490041686 {
		if err := src.check(ctx, def); err != nil {
			return empty, nil, err
		}
		return store.UseMiracleEquipment(ctx, role.ID, slot, id, def)
	}
	reward, err := src.reward(ctx, id, plan, group, row)
	if err != nil {
		return empty, nil, err
	}
	return store.UseBooster(ctx, characters.BoosterUse{Role: role.ID, Slot: slot, Template: id, Count: 1, Origin: fmt.Sprintf("explore:%d:%d", role.ID, time.Now().UnixNano()), Rewards: []characters.BoosterReward{reward}})
}
