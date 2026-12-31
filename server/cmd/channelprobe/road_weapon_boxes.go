package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func roadGearSource(road *catalog.PrimevalRoad, role characters.Role, id uint32, slot uint16, kind string) (catalog.Item, error) {
	if road == nil || road.Loot == nil || role.ID <= 0 {
		return catalog.Item{}, fmt.Errorf("missing road equipment context")
	}
	box := road.Loot.Items[id]
	lo, hi, ok := characters.StackableSlotRange(kind)
	if !ok || !(slot >= lo && slot <= hi || slot >= 3 && slot <= 8) || box.ID != id || !box.Stackable || box.Kind != kind || box.MinimumLevel > int32(role.Level) {
		return catalog.Item{}, fmt.Errorf("invalid road box %d or inventory slot", id)
	}
	return box, nil
}

func roadGearInts(c []pvf.Token, ns ...int32) bool {
	if len(c) != len(ns) {
		return false
	}
	for i, n := range ns {
		if c[i].Type != 0 || c[i].Value != n {
			return false
		}
	}
	return true
}

// These selectors disable the class dropdown. The category uses the original
// client order (including empty columns), not the numeric profession ID.
func roadWeaponCategory(role characters.Role, id uint32, category, branch byte) bool {
	growth := role.Growth
	if growth == 0 {
		growth = characters.CreationGrowth(role.Options)
	}
	switch id {
	case 490044342:
		// The category names in 342 match the avatar selectors (490043457):
		// [at fighter] precedes [fighter], and [at mage] precedes [mage].
		jobs := [...]byte{0, 11, 7, 1, 2, 5, 8, 3, 4, 14, 6, 12, 13, 15, 16, 9, 10, 17}
		if int(category) >= len(jobs) || jobs[category] != role.Profession || branch >= 5 {
			return false
		}
		if role.Profession == 9 || role.Profession == 10 {
			return branch == 0
		}
		return growth == branch+1
	case 490044345:
		support := [...][2]byte{{3, 5}, {4, 1}, {14, 1}, {16, 1}, {5, 5}}
		return int(category) < len(support) && branch == 0 && support[category] == [2]byte{role.Profession, growth}
	}
	return false
}

// One guaranteed enchantment bead and exactly one weapon. Two categories
// contain alternate weapons, so checking only membership in the category
// would permit choosing two weapons and omitting the bead.
func roadWeaponPlan(box catalog.Item, category, branch byte) (singleSelection, uint32, error) {
	invalid := fmt.Errorf("invalid road weapon category %d/%d in %d", category, branch, box.ID)
	dims := catalog.SectionTokens(box.Source, "[booster category num]")
	mode := catalog.SectionTokens(box.Source, "[booster selection num]")
	damage := box.ID == 490044342
	if damage && (!roadGearInts(dims, 2, 18, 5) || !roadGearInts(mode, 2)) ||
		!damage && (box.ID != 490044345 || !roadGearInts(dims, 2, 5, 1) || !roadGearInts(mode, 0)) {
		return singleSelection{}, 0, invalid
	}
	cells := box.Source.Cells
	for i, t := range cells {
		if t.Type != 3 || t.Text != "[booster select category]" || i+3 > len(cells) || !roadGearInts(cells[i+1:i+3], int32(category), int32(branch)) {
			continue
		}
		c := cells[i:]
		start := 3
		if damage {
			if len(c) < 6 || c[3].Text != "[default select]" || !roadGearInts(c[4:6], 1, 490044462) {
				break
			}
			start += 3
		}
		if len(c) < start+11 {
			break
		}
		body := c[start:]
		bead := body[1].Value
		if body[0].Text != "[stackable]" || !roadGearInts(body[1:3], bead, 1) ||
			damage && bead != 490044462 || !damage && bead != 490044463 && bead != 490044464 ||
			body[3].Text != "[/stackable]" || body[4].Text != "[booster equipment upgrade]" || !roadGearInts(body[5:6], 12) ||
			body[6].Text != "[booster equipment separate]" || !roadGearInts(body[7:8], 8) ||
			body[8].Text != "[booster equipment grade]" || !roadGearInts(body[9:10], 5) || body[10].Text != "[equipment]" {
			break
		}
		g, _, err := selectionRowsAt(c, start+10)
		if err != nil || len(g.Rows) > 2 || !damage && len(g.Rows) != 1 {
			break
		}
		for _, row := range g.Rows {
			if row[1] != 1 || row[0] == bead {
				return singleSelection{}, 0, invalid
			}
		}
		g.Rows = append(g.Rows, []int32{bead, 1})
		return singleSelection{mode: mode[0].Value, groups: []catalog.BoxChoice{g}}, uint32(bead), nil
	}
	return singleSelection{}, 0, invalid
}

func roadGearSelection(road *catalog.PrimevalRoad, store *characters.Store, role characters.Role, id uint32, p []byte) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if store == nil || len(p) != 24 || binary.LittleEndian.Uint32(p[2:]) != 1 || !roadWeaponCategory(role, id, p[6], p[7]) {
		return empty, nil, fmt.Errorf("invalid road weapon selection or profession")
	}
	slot := binary.LittleEndian.Uint16(p)
	box, err := roadGearSource(road, role, id, slot, "[booster selection]")
	if err != nil {
		return empty, nil, err
	}
	plan, bead, err := roadWeaponPlan(box, p[6], p[7])
	if err != nil {
		return empty, nil, err
	}
	_, choices, err := plan.choices(p)
	if err != nil {
		return empty, nil, err
	}
	use := characters.BoosterUse{Role: role.ID, Slot: slot, Template: id, Origin: fmt.Sprintf("primeval-road-weapon:%d:%d", role.ID, time.Now().UnixNano())}
	hasBead := false
	for _, j := range choices {
		template := uint32(plan.groups[0].Rows[j][0])
		reward := road.Loot.Items[template]
		if template == bead {
			if reward.Kind != "[enchant waste]" || !addRoadStack(road, &use, int32(bead), 1) {
				return empty, nil, fmt.Errorf("missing road enchantment bead")
			}
			hasBead = true
			continue
		}
		if reward.ID != template || reward.Stackable || reward.Kind != "[weapon]" || reward.MinimumLevel != 115 || reward.Durability == 0 {
			return empty, nil, fmt.Errorf("invalid road weapon %d", template)
		}
		// Grade 5 uses the CN equipment quality seed in the data field.
		use.Rewards = append(use.Rewards, characters.BoosterReward{Template: template, Count: 1, Durability: reward.Durability, Reinforcement: 12, Forge: 8, GradeSeed: 29296})
	}
	if !hasBead || len(use.Rewards) != 2 {
		return empty, nil, fmt.Errorf("road selector requires one weapon and one bead")
	}
	return store.UseBooster(context.Background(), use)
}

// Resolve a [group] only within its own section. Equipment, emblems
// and monster cards all have overlapping numeric keys.
func roadSetList(table catalog.Script, section string, key int32) ([]pvf.Token, error) {
	active := false
	c := table.Cells
	for i, t := range c {
		if t.Text == section {
			active = true
			continue
		}
		if active && t.Text == "[/"+section[1:] {
			break
		}
		if !active || t.Text != "[key]" || i+2 >= len(c) || !roadGearInts(c[i+1:i+2], key) {
			continue
		}
		for j := i + 2; j < len(c) && c[j].Text != "[/group]"; j++ {
			if c[j].Text != "[list]" {
				continue
			}
			for k := j + 1; k < len(c); k++ {
				if c[k].Text == "[/list]" {
					return c[j+1 : k], nil
				}
				if c[k].Type == 3 {
					break
				}
			}
			break
		}
		break
	}
	return nil, fmt.Errorf("missing road equipment table %s %d", section, key)
}

func roadSetRewards(loot *catalog.PrimevalRoadLoot, action int32) ([]characters.BoosterReward, error) {
	combinations := catalog.SectionTokens(loot.OneShot, "[group combination]")
	var groups []pvf.Token
	for i := 0; i+4 <= len(combinations); i += 4 {
		if combinations[i].Type == 0 && combinations[i].Value == action {
			groups = combinations[i+1 : i+4]
			break
		}
	}
	// Both variants have the same 11 pieces, but use different monster cards.
	if !(action == 292 && roadGearInts(groups, 58, 21, 4) || action == 299 && roadGearInts(groups, 58, 21, 5)) {
		return nil, fmt.Errorf("invalid road equipment group %d", action)
	}
	equipment, err := roadSetList(loot.OneShot, "[equipment group]", groups[0].Value)
	if err != nil {
		return nil, err
	}
	emblems, err := roadSetList(loot.OneShot, "[emblem group]", groups[1].Value)
	if err != nil {
		return nil, err
	}
	cards, err := roadSetList(loot.OneShot, "[monster card group]", groups[2].Value)
	if err != nil {
		return nil, err
	}
	kinds := [...]string{"[coat]", "[shoulder]", "[pants]", "[shoes]", "[waist]", "[amulet]", "[wrist]", "[ring]", "[support]", "[magic stone]", "[earring]"}
	if len(equipment) != 2*len(kinds) || len(cards) != len(equipment) || len(emblems) != 0 {
		return nil, fmt.Errorf("incomplete road equipment set")
	}
	rewards := make([]characters.BoosterReward, 0, len(kinds))
	for i, kind := range kinds {
		pos := 2 * i
		id, card := equipment[pos+1], cards[pos+1]
		it := loot.Items[uint32(id.Value)]
		if equipment[pos].Text != kind || cards[pos].Text != kind || id.Type != 0 || id.Value <= 2 ||
			card.Type != 0 || card.Value <= 2 || it.ID != uint32(id.Value) || it.Stackable || it.Kind != kind || it.MinimumLevel != 115 {
			return nil, fmt.Errorf("invalid road set item %s", kind)
		}
		rewards = append(rewards, characters.BoosterReward{Template: it.ID, Count: 1, Durability: it.Durability, Enchant: uint32(card.Value)})
	}
	return rewards, nil
}

func roadGearBox(road *catalog.PrimevalRoad, store *characters.Store, role characters.Role, slot uint16, id uint32) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if store == nil {
		return empty, nil, fmt.Errorf("missing road gear store")
	}
	use := characters.BoosterUse{Role: role.ID, Slot: slot, Template: id, Origin: fmt.Sprintf("primeval-road-gear:%d:%d", role.ID, time.Now().UnixNano())}
	switch id {
	case 490044343, 490044346:
		box, err := roadGearSource(road, role, id, slot, "[booster]")
		if err != nil {
			return empty, nil, err
		}
		target := int32(490044348)
		if id == 490044346 {
			target = 490044355
		}
		c := box.Source.Cells
		for i, t := range c {
			if t.Text != "[booster info]" {
				continue
			}
			if i+8 <= len(c) && c[i+1].Text == "[stackable]" && roadGearInts(c[i+2:i+6], 1, target, 10000, 1) &&
				c[i+6].Text == "[/stackable]" && c[i+7].Text == "[/booster info]" &&
				road.Loot.Items[uint32(target)].Kind == "[waste]" && addRoadStack(road, &use, target, 1) {
				return store.UseBooster(context.Background(), use)
			}
			break
		}
		return empty, nil, fmt.Errorf("invalid road equipment wrapper %d", id)
	case 490044348, 490044355:
		box, err := roadGearSource(road, role, id, slot, "[waste]")
		if err != nil {
			return empty, nil, err
		}
		rule := catalog.SectionTokens(box.Source, "[action type]")
		action := int32(292)
		if id == 490044355 {
			action = 299
		}
		if len(rule) != 2 || rule[0].Text != "[one shot equipment box]" || !roadGearInts(rule[1:], action) {
			return empty, nil, fmt.Errorf("invalid road equipment action %d", id)
		}
		use.Rewards, err = roadSetRewards(road.Loot, action)
		if err != nil {
			return empty, nil, err
		}
		return store.UseBooster(context.Background(), use)
	}
	return empty, nil, fmt.Errorf("unsupported road equipment box %d", id)
}
