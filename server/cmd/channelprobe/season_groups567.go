package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

// The group rates are independent of row counts and of per-group weights.
// SS/S/A produce a selector. B and D place an avatar directly into space 1.
func (m *seasonShop567) grouped(s catalog.Script, avatar map[uint32]bool) error {
	keys := catalog.SectionTokens(s, "[sealing removal item]")
	if len(keys) != 2 || keys[0].Value != 490720606 || keys[1].Value != 2 || !m.items[490720606].Stackable {
		return fmt.Errorf("invalid seal removal rule")
	}
	m.material, m.cost = uint32(keys[0].Value), uint32(keys[1].Value)
	rateStart := slices.IndexFunc(s.Cells, func(t pvf.Token) bool { return t.Type == 3 && t.Text == "[group rate]" })
	if rateStart < 0 || rateStart+11 >= len(s.Cells) || s.Cells[rateStart+11].Text != "[/group rate]" {
		return fmt.Errorf("invalid group rate table")
	}
	var total int64
	for i, tag := range []string{"[ss group]", "[s group]", "[a group]", "[b group]", "[d group]"} {
		group := catalog.SectionTokens(s, tag)
		rates := s.Cells[rateStart+1+i*2:]
		if len(group) < 5 || (len(group)-1)%4 != 0 || group[0].Value != []int32{0, 0, 0, 1, 1}[i] || rates[0].Text != tag || rates[1].Type != 0 || rates[1].Value <= 0 {
			return fmt.Errorf("invalid season pool %s", tag)
		}
		total += int64(rates[1].Value)
		m.rates = append(m.rates, catalog.BoosterEntry{Template: uint32(i), Weight: uint32(rates[1].Value), Count: 1})
		var pool []catalog.BoosterEntry
		for j := 1; j < len(group); j += 4 {
			row := group[j : j+4]
			id := uint32(row[0].Value)
			if row[0].Type != 0 || row[1].Type != 0 || row[2].Type != 0 || row[3].Type != 0 || row[1].Value <= 0 || row[2].Value != 1 || row[3].Value != []int32{1, 1, 0, 0, 0}[i] || i < 3 && m.items[id].Kind != "[booster selection]" || i >= 3 && !avatar[id] {
				return fmt.Errorf("unresolved %s reward %d", tag, id)
			}
			pool = append(pool, catalog.BoosterEntry{Template: id, Weight: uint32(row[1].Value), Count: 1})
		}
		m.pools = append(m.pools, pool)
	}
	if total != 100000 {
		return fmt.Errorf("unexpected group rate total %d", total)
	}
	return nil
}

func (m *seasonShop567) selector(s catalog.Script, avatar map[uint32]bool) (singleSelection, error) {
	var plan singleSelection
	mode := catalog.SectionTokens(s, "[booster selection num]")
	if len(mode) != 1 || mode[0].Value < 0 || mode[0].Value > 1 || len(catalog.SectionTokens(s, "[usable job]")) == 0 {
		return plan, fmt.Errorf("invalid selection metadata")
	}
	plan.mode = mode[0].Value
	seen := map[[2]byte]bool{}
	for i := 0; i < len(s.Cells); i++ {
		if s.Cells[i].Text != "[booster select category]" {
			continue
		}
		g, n, err := selectionCategory(s.Cells[i:])
		if err != nil {
			return plan, err
		}
		i += n - 1
		key := [2]byte{g.Category, g.Subcategory}
		if seen[key] {
			return plan, fmt.Errorf("duplicate selection category")
		}
		seen[key] = true
		for _, row := range g.Rows {
			id := uint32(row[0])
			switch g.Group {
			case "[avatar]":
				if !avatar[id] || row[1] != 1 || row[2] != 3 && row[2] != 4 || row[3] != 0 {
					return plan, fmt.Errorf("unresolved avatar %d", id)
				}
			case "[stackable]", "[etc]":
				if _, err := m.reward(catalog.BoosterEntry{Template: id, Count: uint32(row[1])}); err != nil {
					return plan, err
				}
			default:
				return plan, fmt.Errorf("unsupported group %s", g.Group)
			}
		}
		plan.groups = append(plan.groups, g)
	}
	if len(plan.groups) == 0 {
		return plan, fmt.Errorf("empty selector")
	}
	return plan, nil
}
func (m *seasonShop567) openSelection(s *characters.Store, role characters.Role, id uint32, p []byte, eq *catalog.PVFEquipmentLookup) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if !m.hasSelection(id) || len(p) < 16 || binary.LittleEndian.Uint32(p[2:]) != 1 {
		return empty, nil, fmt.Errorf("invalid season selection")
	}
	slot := binary.LittleEndian.Uint16(p)
	def := m.items[id]
	if slot < 65 || slot > 120 || int32(role.Level) < def.MinimumLevel {
		return empty, nil, fmt.Errorf("invalid selection slot or level")
	}
	job := m.jobs[role.Profession]
	if !slices.ContainsFunc(catalog.SectionTokens(def.Source, "[usable job]"), func(c pvf.Token) bool { return c.Type == 6 && (c.Text == "[all]" || c.Text == job) }) {
		return empty, nil, fmt.Errorf("season box restricted to another job")
	}
	plan := m.selection[id]
	for _, g := range plan.groups {
		if g.Category != p[6] || g.Subcategory != p[7] {
			continue
		}
		if g.Group != "[avatar]" {
			_, ordinals, err := plan.choices(p)
			if err != nil {
				return empty, nil, err
			}
			u := characters.BoosterUse{Role: role.ID, Origin: fmt.Sprintf("season-selection:%d:%d", role.ID, time.Now().UnixNano()), Slot: slot, Template: id, Count: 1}
			for _, idx := range ordinals {
				row := g.Rows[idx]
				reward, err := m.reward(catalog.BoosterEntry{Template: uint32(row[0]), Count: uint32(row[1])})
				if err != nil {
					return empty, nil, err
				}
				u.Rewards = append(u.Rewards, reward)
			}
			return s.UseBooster(context.Background(), u)
		}
		if plan.mode == 1 {
			wanted := binary.LittleEndian.Uint32(p[8:])
			idx := slices.IndexFunc(g.Rows, func(row []int32) bool { return uint32(row[0]) == wanted })
			if idx < 0 {
				return empty, nil, fmt.Errorf("avatar outside selected group")
			}
			g.Rows = g.Rows[idx : idx+1]
		}
		box := catalog.AvatarBox{Source: def.Source, Categories: []catalog.BoxChoice{g}, MinimumLevel: uint32(def.MinimumLevel)}
		c := catalog.AvatarBoxes{Boxes: map[uint32]catalog.AvatarBox{id: box}, Items: map[uint32]catalog.AvatarChoiceItem{}}
		for _, row := range g.Rows {
			key := uint32(row[0])
			item, ok := m.items[key]
			if !ok && eq != nil {
				item, ok = eq.Item(key)
			}
			if !ok || item.Stackable {
				return empty, nil, fmt.Errorf("missing season avatar %d", key)
			}
			opts, err := catalog.AvatarOptions(item.Source, m.cases)
			if err != nil {
				return empty, nil, err
			}
			c.Items[key] = catalog.AvatarChoiceItem{Item: item, Options: opts}
		}
		return openAvatarBox(s, role, id, p, c)
	}
	return empty, nil, fmt.Errorf("unknown season box category")
}
