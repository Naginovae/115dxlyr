package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strconv"
	"strings"
)

// OrdinarySetFame567 is the current native equipment set, independent of
// oath equipment. Each source group may define multiple set contributions.
type ordinaryPointRule567 struct {
	group     int32
	awakening byte
	set       int32
	value     uint32
}
type OrdinarySetFame567 struct {
	byItem        map[uint32][]ordinaryPointRule567
	thresholds    []uint32
	stages        map[int]uint32
	groupItems    map[int32][]uint32
	awakeningFame map[uint32]map[byte]uint32
}

func LoadOrdinarySetFame567(a *pvf.Archive) (*OrdinarySetFame567, error) {
	if a == nil {
		return nil, fmt.Errorf("missing ordinary equipment set archive")
	}
	groups, err := a.Tokens("etc/equipmentgrouping.etc")
	if err != nil {
		return nil, err
	}
	pts, err := a.Tokens("etc/115lvability/setpointinfo.cos")
	if err != nil {
		return nil, err
	}
	c, err := parseOrdinarySetFame567(groups, pts)
	if err != nil {
		return nil, err
	}
	const prefix = "etc/115lvability/equipmentsetpointtable/"
	for _, f := range a.Files() {
		path := strings.ToLower(f.ArchivePath)
		if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, ".etc") {
			continue
		}
		parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(path, prefix), ".etc"), "/")
		if len(parts) != 2 {
			continue
		}
		if _, e := strconv.Atoi(parts[0]); e != nil {
			continue
		}
		stage, e := strconv.Atoi(parts[1])
		if e != nil {
			continue
		}
		if stage < 0 || stage >= len(c.thresholds) {
			continue // unreferenced special-set stage, not in ordinary grade list
		}
		tok, e := a.Tokens(path)
		if e != nil {
			return nil, e
		}
		v, present, ok := ordinarySingleInt(tok, "[fame value]")
		if !present {
			continue
		}
		if !ok || v < 0 {
			return nil, fmt.Errorf("missing ordinary set fame in %s", path)
		}
		if old, exists := c.stages[stage]; exists && old != uint32(v) {
			return nil, fmt.Errorf("conflicting ordinary set fame for stage %d", stage)
		}
		c.stages[stage] = uint32(v)
	}
	fameTokens, e := a.Tokens("etc/famevalueinfo.etc")
	if e != nil {
		return nil, e
	}
	block, e := textSingleBlock(fameTokens, "equipment awakening fame value")
	if e != nil || len(block)%3 != 0 || len(block) == 0 {
		return nil, fmt.Errorf("invalid equipment awakening fame table")
	}
	c.awakeningFame = map[uint32]map[byte]uint32{}
	for i := 0; i < len(block); i += 3 {
		gr, lv, v := block[i], block[i+1], block[i+2]
		if gr.Type != 0 || lv.Type != 0 || v.Type != 0 || lv.Value < 0 || lv.Value > 255 || v.Value < 0 || len(c.groupItems[gr.Value]) == 0 {
			return nil, fmt.Errorf("invalid equipment awakening fame row")
		}
		for _, id := range c.groupItems[gr.Value] {
			if c.awakeningFame[id] == nil {
				c.awakeningFame[id] = map[byte]uint32{}
			}
			if old, ok := c.awakeningFame[id][byte(lv.Value)]; ok && old != uint32(v.Value) {
				return nil, fmt.Errorf("conflicting awakening fame for %d", id)
			}
			c.awakeningFame[id][byte(lv.Value)] = uint32(v.Value)
		}
	}
	c.groupItems = nil
	if len(c.stages) != len(c.thresholds) {
		return nil, fmt.Errorf("incomplete ordinary set fame stages %d/%d", len(c.stages), len(c.thresholds))
	}
	return c, nil
}

func parseOrdinarySetFame567(groups, pts []pvf.Token) (*OrdinarySetFame567, error) {
	groupItems := map[int32][]uint32{}
	var group int32 = -1
	for i, t := range groups {
		if t.Type != 3 {
			continue
		}
		switch t.Text {
		case "[index]":
			if i+1 >= len(groups) || groups[i+1].Type != 0 || groups[i+1].Value < 0 {
				return nil, fmt.Errorf("invalid group index")
			}
			group = groups[i+1].Value
		case "[list]":
			if group < 0 {
				return nil, fmt.Errorf("missing equipment group index")
			}
			if _, ok := groupItems[group]; ok {
				return nil, fmt.Errorf("duplicate equipment group %d", group)
			}
			seen := map[uint32]bool{}
			for j := i + 1; j < len(groups) && groups[j].Type != 3; j++ {
				if groups[j].Type != 0 || groups[j].Value <= 0 {
					return nil, fmt.Errorf("invalid equipment group item")
				}
				id := uint32(groups[j].Value)
				if !seen[id] {
					groupItems[group] = append(groupItems[group], id)
					seen[id] = true
				}
			}
		}
	}
	c := &OrdinarySetFame567{byItem: map[uint32][]ordinaryPointRule567{}, stages: map[int]uint32{}, groupItems: groupItems}
	inside := false
	for i, t := range pts {
		if t.Type != 3 {
			continue
		}
		switch t.Text {
		case "[set point]":
			inside = true
		case "[/set point]":
			inside = false
		case "[info]":
			if !inside {
				continue
			}
			j := i + 1
			for j < len(pts) && !(pts[j].Type == 3 && pts[j].Text == "[/info]") {
				j++
			}
			if j == len(pts) {
				return nil, fmt.Errorf("unclosed equipment set rule")
			}
			read := func(tag string) (int32, bool) {
				v, present, ok := ordinarySingleInt(pts[i+1:j], tag)
				return int32(v), present && ok && v >= -2147483648 && v <= 2147483647
			}
			gr, gok := read("[group]")
			aw, aok := read("[awakening]")
			set, sok := read("[part set index]")
			val, vok := read("[value]")
			if !gok || !aok || !sok || !vok || aw < 0 || aw > 255 || set < -1 || val <= 0 || len(groupItems[gr]) == 0 {
				return nil, fmt.Errorf("invalid ordinary point rule %d/%d/%d/%d", gr, aw, set, val)
			}
			rule := ordinaryPointRule567{gr, byte(aw), set, uint32(val)}
			for _, id := range groupItems[gr] {
				c.byItem[id] = append(c.byItem[id], rule)
			}
		case "[grade list]":
			j := i + 1
			for j < len(pts) && pts[j].Type != 3 {
				j++
			}
			rows := pts[i+1 : j]
			if len(rows) == 0 || len(rows)%6 != 0 {
				return nil, fmt.Errorf("invalid ordinary set grade list")
			}
			for k := 0; k < len(rows); k += 6 {
				v := rows[k+1]
				if v.Type != 0 || v.Value <= 0 || (len(c.thresholds) > 0 && uint32(v.Value) <= c.thresholds[len(c.thresholds)-1]) {
					return nil, fmt.Errorf("invalid ordinary set grade threshold")
				}
				c.thresholds = append(c.thresholds, uint32(v.Value))
			}
		}
	}
	if len(c.byItem) == 0 || len(c.thresholds) == 0 {
		return nil, fmt.Errorf("empty ordinary equipment set tables")
	}
	return c, nil
}

type OrdinarySetPiece567 struct {
	Template  uint32
	Awakening byte
}

func (c *OrdinarySetFame567) Analyze(pieces []OrdinarySetPiece567, lookup *PVFEquipmentLookup) (uint32, uint32, error) {
	if c == nil || lookup == nil {
		return 0, 0, fmt.Errorf("missing ordinary set definition")
	}
	totals := map[int32]uint32{}
	for _, p := range pieces {
		distinct := map[int32]uint32{}
		for _, row := range c.byItem[p.Template] {
			if row.awakening != p.Awakening {
				continue
			}
			set := row.set
			if set == -1 {
				def, ok := lookup.Item(p.Template)
				if !ok {
					return 0, 0, fmt.Errorf("missing ordinary set equipment %d", p.Template)
				}
				v, _, ok := ordinarySingleInt(def.Source.Cells, "[part set index]") // absent index is common set 0
				if !ok || v < 0 {
					return 0, 0, fmt.Errorf("missing part set index for %d", p.Template)
				}
				set = int32(v)
			}
			if old, ok := distinct[set]; ok && old != row.value {
				return 0, 0, fmt.Errorf("conflicting points for %d/%d", p.Template, set)
			}
			distinct[set] = row.value
		}
		for set, v := range distinct {
			totals[set] += v
		}
	}
	var best uint32
	for set, v := range totals {
		if set != 0 && v > best {
			best = v
		}
	}
	points := best + totals[0]
	var fame uint32
	for i, v := range c.thresholds {
		if points < v {
			break
		}
		fame = c.stages[i]
	}
	return points, fame, nil
}

// Direct current PVF contribution; independent of ordinary set points and
// enhancement. Do not apply the separately named artificial-god table.
func (c *OrdinarySetFame567) AwakeningFame(id uint32, level byte) uint32 {
	if c == nil {
		return 0
	}
	return c.awakeningFame[id][level]
}
