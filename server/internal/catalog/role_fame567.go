package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type SeasonFame567 struct {
	minimum byte
	maxXP   []uint32
	fame    []uint32
}

// Current seasonlevel/main.cos explicitly carries the fame for each inclusive
// accumulated-XP band. The old C# PvfSeasonFameCatalog uses these same bands.
func LoadSeasonFame567(a *pvf.Archive) (SeasonFame567, error) {
	var out SeasonFame567
	if a == nil {
		return out, fmt.Errorf("nil season fame archive")
	}
	cells, e := a.Tokens("contents/system/seasonlevel/main.cos")
	if e != nil {
		return out, e
	}
	minimum, has, ok := ordinarySingleInt(cells, "[require minimum level]")
	if !has || !ok || minimum < 1 || minimum > 255 {
		return out, fmt.Errorf("invalid season fame minimum")
	}
	chart, e := textSingleBlock(cells, "exp level chart")
	if e != nil {
		return out, e
	}
	rows, e := textBlocks(chart, "level")
	if e != nil || len(rows) == 0 {
		return out, fmt.Errorf("missing season fame levels: %v", e)
	}
	out.minimum = byte(minimum)
	for i, row := range rows {
		xp, hx, ox := ordinarySingleInt(row, "[acc exp]")
		fame, hf, of := ordinarySingleInt(row, "[add fame value]")
		if !hx || !ox || !hf || !of || xp < 0 || fame < 0 || len(row) == 0 || row[0].Type != 0 || row[0].Value != int32(i+1) || i > 0 && uint32(xp) <= out.maxXP[i-1] {
			return SeasonFame567{}, fmt.Errorf("invalid current season fame level %d", i+1)
		}
		out.maxXP = append(out.maxXP, uint32(xp))
		out.fame = append(out.fame, uint32(fame))
	}
	return out, nil
}
func (s SeasonFame567) Fame(level byte, xp uint32) uint32 {
	if level < s.minimum || len(s.fame) == 0 {
		return 0
	}
	for i, limit := range s.maxXP {
		if xp <= limit {
			return s.fame[i]
		}
	}
	return s.fame[len(s.fame)-1]
}

// StackableFame567 uses the same current source and direct/table fame
// resolver as equipment, but doesn't discard stackable emblem resources.
func StackableFame567(item Item, lookup *PVFEquipmentLookup) (uint32, error) {
	if !item.Stackable || item.ID == 0 || len(item.Source.Cells) == 0 || lookup == nil {
		return 0, fmt.Errorf("invalid stackable fame source")
	}
	return equipmentBaseFame(item.Source, lookup.fameValue)
}
