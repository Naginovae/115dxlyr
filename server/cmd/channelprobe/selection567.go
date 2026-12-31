package main

import (
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

// 56.7.15 sends the original (category, subcategory), including gaps for
// professions with fewer than five specializations in the buff selector.
func parseEquipmentSelection567(box catalog.Item) (singleSelection, error) {
	var empty singleSelection
	if box.Kind != "[booster selection]" || !box.Stackable || box.MinimumLevel != 1 ||
		box.Source.Path != fmt.Sprintf("stackable/490044001/chn_%d.stk", box.ID) {
		return empty, fmt.Errorf("invalid December box identity")
	}
	var dimensions []int32
	var n, choices int
	var mode int32
	switch box.ID {
	case 490044728:
		dimensions, n, choices, mode = []int32{1, 12}, 12, 11, 1
	case 490044738:
		dimensions, n, choices, mode = []int32{2, 12, 3}, 36, 1, 0
	case 490044487:
		dimensions, n, choices, mode = []int32{2, 18, 5}, 67, 12, 1
	default:
		return empty, fmt.Errorf("unknown December selector %d", box.ID)
	}
	raw := box.Source.Cells
	normalized := box.Source
	normalized.Cells = make([]pvf.Token, 0, len(raw))
	matches := func(v []pvf.Token, numbers ...int32) bool {
		if len(v) != len(numbers) {
			return false
		}
		for i, x := range numbers {
			if v[i].Type != 0 || v[i].Value != x {
				return false
			}
		}
		return true
	}
	seen := map[string]bool{}
	groups := 0
	for k := 0; k < len(raw); {
		start := k
		key := raw[k].Text
		if raw[k].Type != 3 {
			return empty, fmt.Errorf("unexpected data in selector %d", box.ID)
		}
		k++
		for k < len(raw) && raw[k].Type != 3 {
			k++
		}
		v := raw[start+1 : k]
		if key == "[booster select category]" {
			width := 1
			if len(dimensions) == 3 {
				width = int(dimensions[2])
			}
			if !matches(v, int32(groups/width), int32(groups%width)) {
				return empty, fmt.Errorf("invalid selector coordinates")
			}
			groups++
			if box.ID == 490044487 && k < len(raw) && raw[k].Text == "[/booster select category]" {
				k++
				continue
			}
		}
		// The NPC shop uses [purchase limit] and [need material] together
		// as an exchange price. A mailed box must never be charged a second time.
		keep := false
		valid := false
		switch key {
		case "[minimum level]":
			valid = matches(v, 1)
			keep = true
		case "[booster category num]":
			valid = matches(v, dimensions...)
			keep = true
		case "[zero price]":
			valid = len(v) == 0
		case "[check inven slot]":
			valid = box.ID != 490044738 && len(v) == 0
		case "[ban tradable soul by disjoint]":
			valid = box.ID != 490044487 && len(v) == 0
		case "[cool time]":
			valid = box.ID == 490044738 && matches(v, 100)
		case "[need material]":
			valid = box.ID == 490044728 && matches(v, 490043832, 100) || box.ID == 490044487 && matches(v, 490043363, 40)
		case "[purchase limit]":
			valid = len(v) == 3 && v[0].Text == "integration" && matches(v[2:], 3) &&
				(box.ID == 490044728 && v[1].Text == "weekly" || box.ID == 490044487 && v[1].Text == "accumulate")
		case "[/need material]", "[/purchase limit]":
			valid = len(v) == 0 && seen["["+key[2:]]
		default:
			normalized.Cells = append(normalized.Cells, raw[start:k]...)
			continue
		}
		if seen[key] || !valid {
			return empty, fmt.Errorf("unexpected selector %d condition %s", box.ID, key)
		}
		seen[key] = true
		if keep {
			normalized.Cells = append(normalized.Cells, raw[start:k]...)
		}
	}
	if !seen["[zero price]"] || !seen["[booster category num]"] ||
		seen["[ban tradable soul by disjoint]"] != (box.ID != 490044487) ||
		seen["[cool time]"] != (box.ID == 490044738) ||
		box.ID != 490044738 && (!seen["[check inven slot]"] || !seen["[/need material]"] || !seen["[/purchase limit]"]) ||
		(box.ID == 490044487 && groups != 90) {
		return empty, fmt.Errorf("incomplete selector %d", box.ID)
	}
	plan, err := parseSingleSelection(normalized)
	if err != nil {
		return empty, err
	}
	if plan.mode != mode || len(plan.groups) != n {
		return empty, fmt.Errorf("incorrect category count in %d", box.ID)
	}
	for _, g := range plan.groups {
		if g.Group != "[equipment]" || len(g.Rows) != choices {
			return empty, fmt.Errorf("invalid equipment choices")
		}
		for _, r := range g.Rows {
			if r[1] != 1 {
				return empty, fmt.Errorf("unexpected equipment quantity")
			}
		}
	}
	return plan, nil
}

func selection567Equipment(equipment *catalog.PVFEquipmentLookup, box uint32, g catalog.BoxChoice, ordinal int) (catalog.Item, error) {
	kinds := [...]string{"[weapon]", "[coat]", "[pants]", "[shoulder]", "[waist]", "[shoes]", "[amulet]", "[wrist]", "[ring]", "[support]", "[magic stone]", "[earring]"}
	level := int32(115)
	pos := ordinal
	switch box {
	case 490044738:
		pos = 6 + int(g.Subcategory)
	case 490044728:
		pos++
	case 490044487:
		level = 100
	default:
		return catalog.Item{}, fmt.Errorf("unknown equipment selector")
	}
	id := uint32(g.Rows[ordinal][0])
	def, ok := equipment.Item(id)
	if !ok || def.ID != id || def.Stackable || def.MinimumLevel != level || pos >= len(kinds) || kinds[pos] != def.Kind {
		return catalog.Item{}, fmt.Errorf("incompatible December reward %d", id)
	}
	return def, nil
}

// None of these three scripts restricts use to [village]. The CMD160
// dispatcher already checks that the role is in town, including Seria.
func openSelection567(store *characters.Store, role characters.Role, p []byte, box catalog.Item, tickets *catalog.UpgradeTicketCatalog, equipment *catalog.PVFEquipmentLookup, _ bool) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	if store == nil || role.ID <= 0 || tickets == nil || !tickets.Source.PermanentItems || equipment == nil ||
		int32(role.Level) < box.MinimumLevel || len(p) != 16 || binary.LittleEndian.Uint32(p[2:]) != 1 {
		return empty, nil, fmt.Errorf("invalid December selection request")
	}
	plan, err := parseEquipmentSelection567(box)
	if err != nil {
		return empty, nil, err
	}
	group, ids, err := plan.choices(p)
	if err != nil {
		return empty, nil, err
	}
	def, err := selection567Equipment(equipment, box.ID, plan.groups[group], ids[0])
	if err != nil {
		return empty, nil, err
	}
	return store.UseSelection567(context.Background(), role.ID, binary.LittleEndian.Uint16(p), box.ID, def)
}
