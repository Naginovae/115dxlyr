package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// OathSeason567 is independent of the active slot-49 item and its big node.
type OathSeason567 struct {
	minimum byte
	upper   []uint32
	itemXP  map[[2]int32]uint32
}

func (s OathSeason567) InitialLevel(characterLevel byte) uint32 {
	return s.Level(characterLevel, 0)
}

func (s OathSeason567) Level(characterLevel byte, xp uint32) uint32 {
	if characterLevel < s.minimum || len(s.upper) == 0 {
		return 0
	}
	for i, limit := range s.upper {
		if xp <= limit {
			return uint32(i + 1)
		}
	}
	return uint32(len(s.upper))
}

func (s OathSeason567) MaximumXP() uint32 {
	if len(s.upper) == 0 {
		return 0
	}
	return s.upper[len(s.upper)-1]
}

// ItemExperience follows the item's source and difficulty, never a client value.
// Only unrestricted town items without a weekly penalty can use this route.
func (s OathSeason567) ItemExperience(it Item, level byte) (source, xp uint32) {
	if !it.Stackable || it.Kind != "[etc]" || s.InitialLevel(level) == 0 || int32(level) < it.MinimumLevel {
		return 0, 0
	}
	c := it.Source.Cells
	job, place, action := section(c, "[usable job]"), section(c, "[action usable place]"), section(c, "[action type]")
	if len(job) != 1 || job[0].Text != "[all]" || len(place) != 2 || place[0].Text != "[seria room]" || place[1].Text != "[village]" ||
		len(action) != 4 || action[0].Text != "[season level system exp]" || action[1].Type != 0 || action[1].Value != 5 || action[2].Type != 0 || action[3].Type != 0 {
		return 0, 0
	}
	return uint32(action[2].Value), s.itemXP[[2]int32{action[2].Value, action[3].Value}]
}

func LoadOathSeason567(a *pvf.Archive) (OathSeason567, error) {
	if a == nil {
		return OathSeason567{}, fmt.Errorf("missing CN oath season scripts")
	}
	cells, err := a.Tokens("contents/system/seasonlevel/main.cos")
	if err != nil {
		return OathSeason567{}, err
	}
	return parseOathSeason567(cells)
}

func parseOathSeason567(cells []pvf.Token) (OathSeason567, error) {
	var out OathSeason567
	id, _, valid := ordinarySingleInt(cells, "[season id]")
	minimum, _, minOK := ordinarySingleInt(cells, "[require minimum level]")
	if !valid || id != 1 || !minOK || minimum != 115 {
		return out, fmt.Errorf("unsupported CN oath season %d at character level %d", id, minimum)
	}
	chart, err := textSingleBlock(cells, "exp level chart")
	if err != nil {
		return out, err
	}
	rows, err := textBlocks(chart, "level")
	if err != nil || len(rows) == 0 {
		return out, fmt.Errorf("missing oath season level chart")
	}
	// Each [acc exp] is an inclusive upper bound. The first band starts at
	// zero accumulated XP; no dungeon completion or claim is implied.
	out.minimum = byte(minimum)
	for i, row := range rows {
		upper, hasUpper, ok := ordinarySingleInt(row, "[acc exp]")
		if len(row) < 2 || row[0].Type != 0 || row[0].Value != int32(i+1) || row[1].Type != 3 || !ok || !hasUpper || upper < 0 || i > 0 && uint32(upper) <= out.upper[i-1] {
			return OathSeason567{}, fmt.Errorf("invalid oath season level %d", i+1)
		}
		out.upper = append(out.upper, uint32(upper))
	}
	categories, err := textBlocks(cells, "dungeon category")
	if err != nil {
		return OathSeason567{}, err
	}
	out.itemXP = make(map[[2]int32]uint32)
	for _, cat := range categories {
		kind, idx, exp := section(cat, "[type]"), section(cat, "[dungeon index]"), section(cat, "[default exp]")
		penalty, present, ok := ordinarySingleInt(cat, "[enable penalty rule set]")
		if len(kind) != 1 || kind[0].Text != "etc" || !present || !ok || penalty != 0 || len(idx) != 2 || idx[0].Type != 0 || idx[0].Value <= 0 ||
			len(exp) < 3 || len(exp)%2 != 1 || exp[0].Type != 0 || exp[0].Value != -1 {
			continue
		}
		for i := 1; i < len(exp); i += 2 {
			key := [2]int32{idx[0].Value, exp[i].Value}
			if exp[i].Type != 0 || exp[i].Value < 0 || exp[i].Value > 255 || exp[i+1].Type != 0 || exp[i+1].Value <= 0 || out.itemXP[key] != 0 {
				return OathSeason567{}, fmt.Errorf("invalid oath item experience row %v", key)
			}
			out.itemXP[key] = uint32(exp[i+1].Value)
		}
	}
	return out, nil
}
