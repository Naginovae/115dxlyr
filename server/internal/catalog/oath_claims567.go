package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type OathStageReward567 struct {
	Level, Mask, Count uint32
	Item               Item
}
type OathClaims567 struct {
	Season              OathSeason567
	MaximumAcquisitions uint32
	stages              map[uint32]OathStageReward567
	equipment           []Item
}

func (c OathClaims567) Stage(level uint32) (OathStageReward567, bool) {
	r, ok := c.stages[level]
	return r, ok
}
func (c OathClaims567) Equipment(index uint32) (Item, bool) {
	if index >= uint32(len(c.equipment)) {
		return Item{}, false
	}
	return c.equipment[index], true
}
func (c OathClaims567) EquipmentCount() int { return len(c.equipment) }
func (c OathClaims567) EarnedAcquisitions(level byte, xp uint32) uint32 {
	current := c.Season.Level(level, xp)
	max := uint32(len(c.Season.upper))
	if c.MaximumAcquisitions > max {
		return 0
	}
	if current <= max-c.MaximumAcquisitions {
		return 0
	}
	return min(c.MaximumAcquisitions, current-max+c.MaximumAcquisitions)
}
func LoadOathClaims567(a *pvf.Archive) (OathClaims567, error) {
	var out OathClaims567
	if a == nil {
		return out, fmt.Errorf("oath claim source absent")
	}
	var err error
	out.Season, err = LoadOathSeason567(a)
	if err != nil {
		return out, err
	}
	cells, err := a.Tokens("contents/system/seasonlevel/main.cos")
	if err != nil {
		return out, err
	}
	max, present, ok := ordinarySingleInt(cells, "[max oath acquisition count]")
	if !present || !ok || max <= 0 || int(max) > len(out.Season.upper) {
		return out, fmt.Errorf("invalid oath acquisition cap")
	}
	out.MaximumAcquisitions = uint32(max)
	list, err := textSingleBlock(cells, "oath equipment list")
	if err != nil {
		return out, err
	}
	eqLookup, err := NewPVFEquipmentLookup(a)
	if err != nil {
		return out, err
	}
	seen := map[uint32]bool{}
	for _, v := range list {
		if v.Type != 0 || v.Value <= 0 || seen[uint32(v.Value)] {
			return out, fmt.Errorf("invalid oath equipment list")
		}
		id := uint32(v.Value)
		seen[id] = true
		it, ok := eqLookup.Item(id)
		if !ok || it.Kind != "[oath]" || it.Stackable {
			return out, fmt.Errorf("invalid source oath equipment %d", id)
		}
		out.equipment = append(out.equipment, it)
	}
	if len(out.equipment) == 0 {
		return out, fmt.Errorf("empty oath acquisition equipment")
	}
	stackList, err := a.Tokens("list/stackable.lst")
	if err != nil {
		return out, err
	}
	paths, err := IndexedPaths(stackList)
	if err != nil {
		return out, err
	}
	rewards, err := textSingleBlock(cells, "mist oath level reward")
	if err != nil {
		return out, err
	}
	levels, err := textBlocks(rewards, "level")
	if err != nil || len(levels) == 0 {
		return out, fmt.Errorf("missing oath rewards")
	}
	out.stages = map[uint32]OathStageReward567{}
	var used uint32
	for _, row := range levels {
		if len(row) == 0 || row[0].Type != 0 || row[0].Value <= 0 || int(row[0].Value) > len(out.Season.upper) {
			return out, fmt.Errorf("invalid oath stage")
		}
		lvl := uint32(row[0].Value)
		mask, exists, ok := ordinarySingleInt(row, "[bit mask]")
		values := section(row, "[reward]")
		if _, dup := out.stages[lvl]; dup || !exists || !ok || mask <= 0 || used&uint32(mask) != 0 || len(values) != 2 || values[0].Type != 0 || values[0].Value <= 0 || values[1].Type != 0 || values[1].Value <= 0 {
			return out, fmt.Errorf("invalid oath stage reward %d", lvl)
		}
		id, count := uint32(values[0].Value), uint32(values[1].Value)
		path, ok := paths[id]
		if !ok {
			return out, fmt.Errorf("stage item %d missing from stackable source", id)
		}
		script, err := ReadScript(a, path)
		if err != nil {
			return out, err
		}
		it, err := ProjectBoxItem(id, script, true)
		if err != nil {
			return out, fmt.Errorf("stage %d item %d: %w", lvl, id, err)
		}
		out.stages[lvl] = OathStageReward567{Level: lvl, Mask: uint32(mask), Count: count, Item: it}
		used |= uint32(mask)
	}
	return out, nil
}
