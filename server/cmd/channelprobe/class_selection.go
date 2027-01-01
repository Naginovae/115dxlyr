package main

import (
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

// The 18x5 selectors retain empty cells in the script. C160 addresses the
// original cells, not the position in a compacted list of nonempty groups.
type classSelector struct {
	tickets               *catalog.UpgradeTicketCatalog
	kind                  string
	directWeapon          bool
	width, total, visited int
	tier                  int32
	emblems               map[[2]int32][]int32
}

func classSelectorFor(s catalog.Script, tickets *catalog.UpgradeTicketCatalog) *classSelector {
	for i, t := range s.Cells {
		if t.Type != 3 || t.Text != "[booster select category]" || i+3 >= len(s.Cells) {
			continue
		}
		switch s.Cells[i+3].Text {
		case "[recommend]":
			return &classSelector{tickets: tickets, kind: "[weapon]"}
		case "[emblem list]":
			return &classSelector{tickets: tickets, kind: "[avatar emblem]"}
		}
	}
	// Earlier soul weapon boxes use a direct sixteen-by-five grid, without
	// recommendation blocks. Detect the exact authored grid shape and automatic
	// class selection flag; every cell is still validated by category().
	shape, auto := catalog.SectionTokens(s, "[booster category num]"), catalog.SectionTokens(s, "[default select auto job and growType]")
	if len(shape) == 3 && shape[0].Type == 0 && shape[0].Value == 2 && shape[1].Type == 0 && shape[1].Value == 16 && shape[2].Type == 0 && shape[2].Value == 5 && len(auto) == 1 && auto[0].Type == 0 && auto[0].Value == 1 {
		nonempty := false
		valid := true
		for i, t := range s.Cells {
			if t.Type == 3 && t.Text == "[booster select category]" {
				if i+3 >= len(s.Cells) || s.Cells[i+3].Type != 3 {
					valid = false
					break
				}
				switch s.Cells[i+3].Text {
				case "[equipment]":
					nonempty = true
				case "[/booster select category]":
				default:
					valid = false
				}
			}
		}
		if valid && nonempty {
			return &classSelector{tickets: tickets, kind: "[weapon]", directWeapon: true}
		}
	}
	return nil
}

func (c *classSelector) field(key string, v []pvf.Token, seen map[string]bool) (bool, error) {
	valid := false
	switch key {
	case "[booster category num]":
		if c.directWeapon && len(v) == 3 && v[0].Type == 0 && v[0].Value == 2 && v[1].Type == 0 && v[1].Value == 16 && v[2].Type == 0 && v[2].Value == 5 {
			c.width, c.total, valid = 5, 80, true
		} else if !c.directWeapon && len(v) == 3 && v[0].Type == 0 && v[0].Value == 2 && v[1].Type == 0 && v[1].Value == 18 && v[2].Type == 0 && v[2].Value == 5 {
			c.width, c.total, valid = 5, 90, true
		} else if c.kind == "[avatar emblem]" && len(v) == 1 && v[0].Type == 0 && v[0].Value == 0 {
			c.width, c.total, valid = 1, 1, true
		}
	case "[action usable place]":
		// These town-only weapon boxes are also submitted in Seria's room.
		// The C160 dispatcher already excludes dungeons and pending travel.
		return c.kind == "[weapon]" && len(v) == 1 && v[0].Type == 6 && v[0].Text == "[village]", nil
	case "[ban tradable soul by disjoint]":
		valid = c.kind == "[weapon]" && len(v) == 0
	case "[need material]":
		// On exchange emblems this is the shop's purchase price, paired
		// with an account purchase limit. Opening an owned box is free.
		valid = c.kind == "[avatar emblem]" && len(v) == 2 && v[0].Type == 0 && v[0].Value > 2 && v[1].Type == 0 && v[1].Value > 0
	case "[purchase limit]":
		valid = c.kind == "[avatar emblem]" && len(v) == 3 && v[0].Type == 6 && v[0].Text == "account" &&
			v[1].Type == 6 && v[1].Text == "accumulate" && v[2].Type == 0 && v[2].Value > 0
	case "[/need material]", "[/purchase limit]":
		valid = len(v) == 0 && seen["["+key[2:]]
	default:
		return false, nil
	}
	if seen[key] || !valid {
		return false, fmt.Errorf("invalid class selector field %s", key)
	}
	seen[key] = true
	return true, nil
}

func (c *classSelector) validate(plan singleSelection, seen map[string]bool) error {
	if c.total == 0 || c.visited != c.total || plan.mode != 1 ||
		seen["[need material]"] != seen["[/need material]"] || seen["[purchase limit]"] != seen["[/purchase limit]"] ||
		seen["[need material]"] != seen["[purchase limit]"] {
		return fmt.Errorf("incomplete class selector")
	}
	return nil
}

func (c *classSelector) category(t []pvf.Token) (catalog.BoxChoice, int, error) {
	var g catalog.BoxChoice
	if len(t) < 4 || c.visited >= c.total || t[1].Type != 0 || t[2].Type != 0 || t[3].Type != 3 ||
		int(t[1].Value) != c.visited/c.width || int(t[2].Value) != c.visited%c.width {
		return g, 0, fmt.Errorf("invalid class selector coordinates")
	}
	c.visited++
	g.Category, g.Subcategory = byte(t[1].Value), byte(t[2].Value)
	if t[3].Text == "[/booster select category]" {
		return g, 4, nil
	}
	if c.directWeapon {
		if t[3].Text != "[equipment]" {
			return g, 0, fmt.Errorf("unexpected direct soul weapon group")
		}
		group, n, err := selectionRowsAt(t, 3)
		if err != nil {
			return g, 0, err
		}
		for _, row := range group.Rows {
			if row[1] != 1 {
				return g, 0, fmt.Errorf("invalid direct weapon quantity")
			}
		}
		return group, n, nil
	}
	if c.kind == "[weapon]" {
		// [recommend] is a display hint. Its IDs must belong to the
		// following equipment list and do not add any extra grants.
		if len(t) < 8 || t[3].Text != "[recommend]" || t[4].Type != 0 || t[4].Value < 1 || int(t[4].Value) > len(t)-6 {
			return g, 0, fmt.Errorf("invalid weapon recommendations")
		}
		end := 5 + int(t[4].Value)
		if t[end].Type != 3 || t[end].Text != "[equipment]" {
			return g, 0, fmt.Errorf("invalid recommended weapon group")
		}
		group, n, err := selectionRowsAt(t, end)
		if err != nil {
			return g, 0, err
		}
		available := make(map[int32]bool, len(group.Rows))
		for _, row := range group.Rows {
			if row[1] != 1 {
				return g, 0, fmt.Errorf("invalid weapon quantity")
			}
			available[row[0]] = true
		}
		for _, r := range t[5:end] {
			if r.Type != 0 || !available[r.Value] {
				return g, 0, fmt.Errorf("unknown or repeated weapon recommendation")
			}
			delete(available, r.Value)
		}
		return group, n, nil
	}
	if len(t) < 10 || t[3].Text != "[emblem list]" || t[4].Type != 0 || t[4].Value != 1 ||
		t[5].Type != 0 || t[6].Type != 0 || t[7].Type != 0 || t[8].Type != 3 || t[8].Text != "[/emblem list]" ||
		t[9].Type != 3 || t[9].Text != "[/booster select category]" {
		return g, 0, fmt.Errorf("invalid emblem selection group")
	}
	if c.emblems == nil {
		c.tier = t[5].Value
		table, err := c.tickets.EmblemSelectionTable(c.tier)
		if err != nil {
			return g, 0, err
		}
		c.emblems = table
	}
	pool := c.emblems[[2]int32{t[6].Value, t[7].Value}]
	if t[5].Value != c.tier || len(pool) == 0 {
		return g, 0, fmt.Errorf("unknown emblem class or tier")
	}
	g.Group = "[stackable]"
	for _, item := range pool {
		g.Rows = append(g.Rows, []int32{item, 1})
	}
	return g, 10, nil
}
