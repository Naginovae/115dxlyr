package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

// The damage-dealer selector has a recommendation, not a locked job.
// Its nonempty categories each offer the same four boxes. The two other
// selectors have no dropdown and deliver every row in their only category.
func roadTrioPlan(box catalog.Item, category, branch byte) (singleSelection, error) {
	bad := fmt.Errorf("invalid road selector %d category %d/%d", box.ID, category, branch)
	dims := catalog.SectionTokens(box.Source, "[booster category num]")
	mode := catalog.SectionTokens(box.Source, "[booster selection num]")
	group, count := "[etc]", 3
	switch box.ID {
	case 490044344:
		if !roadGearInts(dims, 2, 18, 5) || !roadGearInts(mode, 1) || category >= 18 || branch >= 5 {
			return singleSelection{}, bad
		}
		count = 4
	case 490044347, 490044362:
		if !roadGearInts(dims, 0) || !roadGearInts(mode, 0) || category != 0 || branch != 0 {
			return singleSelection{}, bad
		}
		if box.ID == 490044347 {
			group = "[equipment]"
		}
	default:
		return singleSelection{}, bad
	}
	for i, t := range box.Source.Cells {
		c := box.Source.Cells[i:]
		if t.Type != 3 || t.Text != "[booster select category]" || len(c) < 4 || !roadGearInts(c[1:3], int32(category), int32(branch)) {
			continue
		}
		start := 3
		if box.ID == 490044344 {
			if len(c) < 7 || c[3].Text != "[recommend]" || c[4].Type != 0 || c[4].Value < 1 || c[4].Value > 2 {
				return singleSelection{}, bad
			}
			start = 5 + int(c[4].Value)
			for _, rec := range c[5:start] {
				if rec.Type != 0 || rec.Value < 490044358 || rec.Value > 490044361 {
					return singleSelection{}, bad
				}
			}
		}
		g, _, err := selectionRowsAt(c, start)
		if err != nil || g.Group != group || len(g.Rows) != count {
			return singleSelection{}, bad
		}
		for _, r := range g.Rows {
			if r[1] != 1 || box.ID == 490044344 && (r[0] < 490044358 || r[0] > 490044361) {
				return singleSelection{}, bad
			}
		}
		return singleSelection{mode: mode[0].Value, groups: []catalog.BoxChoice{g}}, nil
	}
	return singleSelection{}, bad
}

// Both [etc] and [equipment] groups can mix different bag spaces. Resolve
// all three templates before consumption, preserving the C160 reply order.
func roadTrioRewards(loot *catalog.PrimevalRoadLoot, box uint32, ids [3]uint32) ([]characters.BoosterReward, error) {
	kinds := map[string]bool{"[artifact red]": true, "[artifact blue]": true, "[artifact green]": true}
	if box == 490044362 {
		kinds = map[string]bool{"[creature]": true, "[title name]": true, "[aurora avatar]": true}
	}
	rewards := make([]characters.BoosterReward, 0, len(ids))
	for _, id := range ids {
		it := loot.Items[id]
		if id == 0 || it.ID != id || it.Stackable || !kinds[it.Kind] {
			return nil, fmt.Errorf("invalid or repeated road reward %d in %d", id, box)
		}
		delete(kinds, it.Kind)
		r := characters.BoosterReward{Template: id, Count: 1, Durability: it.Durability}
		switch it.Kind {
		case "[title name]":
			// Ordinary equipment bag.
		case "[aurora avatar]":
			r.Avatar = true
		default:
			if !characters.SupportedCreature(id, it.Kind) {
				return nil, fmt.Errorf("unsupported road companion %d", id)
			}
			r.CreatureKind = it.Kind
		}
		rewards = append(rewards, r)
	}
	return rewards, nil
}

func roadTrioSelection(road *catalog.PrimevalRoad, store *characters.Store, role characters.Role, id uint32, p []byte) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if store == nil || len(p) < 16 || binary.LittleEndian.Uint32(p[2:]) != 1 {
		return empty, nil, fmt.Errorf("invalid road trio request")
	}
	slot := binary.LittleEndian.Uint16(p)
	box, err := roadGearSource(road, role, id, slot, "[booster selection]")
	if err != nil {
		return empty, nil, err
	}
	plan, err := roadTrioPlan(box, p[6], p[7])
	if err != nil {
		return empty, nil, err
	}
	_, selected, err := plan.choices(p)
	if err != nil {
		return empty, nil, err
	}
	use := characters.BoosterUse{Role: role.ID, Slot: slot, Template: id, Count: 1, Origin: fmt.Sprintf("road-selection:%d:%d", role.ID, time.Now().UnixNano())}
	rows := plan.groups[0].Rows
	if id == 490044344 {
		target := rows[selected[0]][0]
		if road.Loot.Items[uint32(target)].Kind != "[booster]" || !addRoadStack(road, &use, target, 1) {
			return empty, nil, fmt.Errorf("missing road artifact box %d", target)
		}
	} else {
		var ids [3]uint32
		for i, index := range selected {
			ids[i] = uint32(rows[index][0])
		}
		use.Rewards, err = roadTrioRewards(road.Loot, id, ids)
		if err != nil {
			return empty, nil, err
		}
	}
	return store.UseBooster(context.Background(), use)
}

func roadTrioBox(road *catalog.PrimevalRoad, store *characters.Store, role characters.Role, slot uint16, id uint32) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if store == nil || id < 490044358 || id > 490044361 {
		return empty, nil, fmt.Errorf("unsupported road artifact box %d", id)
	}
	box, err := roadGearSource(road, role, id, slot, "[booster]")
	if err != nil {
		return empty, nil, err
	}
	// These are three independent deterministic groups, not three
	// weighted outcomes of one draw.
	var ids [3]uint32
	for i, t := range box.Source.Cells {
		if t.Type != 3 || t.Text != "[booster info]" {
			continue
		}
		c := box.Source.Cells[i+1:]
		end := 6 * len(ids)
		if len(c) <= end || c[end].Text != "[/booster info]" {
			break
		}
		for j := range ids {
			row := c[j*6 : j*6+6]
			if row[0].Text != "[etc]" || row[5].Text != "[/etc]" || row[2].Value <= 2 || !roadGearInts(row[1:5], 1, row[2].Value, 1000, 1) {
				return empty, nil, fmt.Errorf("invalid road artifact group %d in %d", j, id)
			}
			ids[j] = uint32(row[2].Value)
		}
		rewards, err := roadTrioRewards(road.Loot, id, ids)
		if err != nil {
			return empty, nil, err
		}
		return store.UseBooster(context.Background(), characters.BoosterUse{
			Role: role.ID, Slot: slot, Template: id, Count: 1, Rewards: rewards,
			Origin: fmt.Sprintf("road-artifacts:%d:%d", role.ID, time.Now().UnixNano()),
		})
	}
	return empty, nil, fmt.Errorf("incomplete road artifact box %d", id)
}
