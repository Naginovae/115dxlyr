package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

// The 18 pet groups use the same two-column layout as equipment. Adapt
// only the audited box locally, leaving other selectors unchanged.
func carnivalPetSelection(box catalog.Item) (singleSelection, error) {
	var empty singleSelection
	if !box.Stackable || box.ID != 490044386 || box.Kind != "[booster selection]" || box.Source.Path != "stackable/490044001/chn_490044386.stk" {
		return empty, fmt.Errorf("invalid carnival pet selector")
	}
	s := box.Source
	s.Cells = slices.Clone(s.Cells)
	groups := 0
	for i, t := range s.Cells {
		if t.Type != 3 {
			continue
		}
		switch t.Text {
		case "[creature]":
			s.Cells[i].Text = "[equipment]"
			groups++
		case "[/creature]":
			s.Cells[i].Text = "[/equipment]"
		case "[equipment]", "[/equipment]":
			return empty, fmt.Errorf("mixed carnival rewards")
		}
	}
	plan, err := parseSingleSelection(s)
	if err != nil {
		return empty, err
	}
	if groups != 18 || len(plan.groups) != 18 || plan.mode != 1 {
		return empty, fmt.Errorf("invalid carnival groups")
	}
	seen := map[int32]bool{}
	for i, g := range plan.groups {
		if int(g.Category) != i || g.Subcategory != 0 || g.Group != "[equipment]" {
			return empty, fmt.Errorf("invalid carnival pet category")
		}
		for _, r := range g.Rows {
			if r[0] < 400991419 || r[0] > 400991489 || seen[r[0]] || r[1] != 1 {
				return empty, fmt.Errorf("invalid carnival pet row")
			}
			seen[r[0]] = true
		}
	}
	if len(seen) != 71 {
		return empty, fmt.Errorf("missing carnival pet")
	}
	return plan, nil
}

func openCarnivalPet(store *characters.Store, role characters.Role, p []byte, box catalog.Item, index *sql.DB, equipment *catalog.PVFEquipmentLookup) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if store == nil || index == nil || equipment == nil || !permanentItems || role.Level < 1 || int32(role.Level) < box.MinimumLevel || len(p) != 16 || binary.LittleEndian.Uint32(p[2:]) != 1 {
		return empty, nil, fmt.Errorf("invalid carnival pet selection")
	}
	plan, err := carnivalPetSelection(box)
	if err != nil {
		return empty, nil, err
	}
	i, rows, err := plan.choices(p)
	if err != nil {
		return empty, nil, err
	}
	id := uint32(plan.groups[i].Rows[rows[0]][0])
	def, ok := equipment.Item(id)
	if !ok || def.ID != id || def.Kind != "[creature]" || def.Stackable || def.MinimumLevel != 1 {
		return empty, nil, fmt.Errorf("unsupported carnival pet %d", id)
	}
	ctx := context.Background()
	var name string
	err = index.QueryRowContext(ctx, "SELECT d.name FROM item d JOIN items i ON i.id=d.id WHERE d.id=? AND d.type='[creature]' AND d.level=1 AND i.kind=d.type AND i.stackable=0 AND i.durability=? AND i.source=? COLLATE NOCASE", id, def.Durability, def.Source.Path).Scan(&name)
	if err != nil {
		return empty, nil, err
	}
	return store.UseCarnivalPet(ctx, role.ID, binary.LittleEndian.Uint16(p), id, name, def.Durability)
}
