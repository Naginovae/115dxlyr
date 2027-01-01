package catalog

import (
	"fmt"
	"sort"
)

// Verified 56.7.15 original local PVF: character/expertjob.etc and all four
// character/expertjob/*.exj scripts. Machine level and proficiency level are
// distinct: the former is stored in ExpertInitial.Level for jobs 1 and 3.
var expertXP567 = [...]uint32{20, 133, 246, 359, 472, 585, 698, 811, 939, 1067, 1195}
var expertCharacterRequirements567 = [...]byte{20, 20, 30, 30, 40, 40, 50, 50, 60, 60, 70}
var expertRecipes567 = map[byte]map[uint32]uint32{
	1: {10015129: 1, 10015130: 4, 10015131: 7, 10015132: 9, 10159564: 10, 10015151: 11},
	2: {2600149: 1}, 4: {2600083: 1},
}
var expertRarityLevel567 = map[byte]uint32{0: 1, 1: 4, 2: 7, 3: 9, 6: 10, 4: 11}

func ExpertLevel567(state ExpertInitial, characterLevel byte) uint32 {
	if state.Type < 1 || state.Type > 4 || characterLevel < 20 {
		return 0
	}
	n := uint32(1)
	for i, v := range expertXP567 {
		if state.Experience < v || i+1 >= len(expertXP567) || characterLevel < expertCharacterRequirements567[i+1] {
			break
		}
		n++
	}
	return n
}

// Keep learned recipes already present in a migrated save, restore only
// actual automatically learned recipes, and derive qualification by real XP.
func ProjectExpert567(state ExpertInitial, characterLevel byte) ExpertInitial {
	level := ExpertLevel567(state, characterLevel)
	if level == 0 {
		return state
	}
	if state.Type == 2 || state.Type == 4 {
		state.Level = level
	}
	seen := make(map[uint32]bool)
	recipes := make([]uint32, 0, len(state.Recipes)+6)
	for _, id := range state.Recipes {
		if id != 0 && !seen[id] {
			seen[id] = true
			recipes = append(recipes, id)
		}
	}
	for id, required := range expertRecipes567[state.Type] {
		if required <= level && !seen[id] {
			seen[id] = true
			recipes = append(recipes, id)
		}
	}
	sort.Slice(recipes, func(i, j int) bool { return recipes[i] < recipes[j] })
	state.Recipes = recipes
	if state.Type == 1 {
		state.Qualifications = nil
		for rarity, required := range expertRarityLevel567 {
			if required <= level {
				state.Qualifications = append(state.Qualifications, rarity)
			}
		}
		sort.Slice(state.Qualifications, func(i, j int) bool { return state.Qualifications[i] < state.Qualifications[j] })
	}
	return state
}

type ExpertMachineQuote567 struct {
	After ExpertInitial
	Cost  uint32
}

var expertRepair567 = [...][2]uint32{{10000, 300}, {15000, 300}, {20000, 300}, {25000, 300}, {30000, 300}, {40000, 300}, {50000, 300}, {50000, 400}, {50000, 500}, {60000, 600}, {60000, 700}}
var expertUpgrade567 = [...]uint32{0, 30000, 50000, 100000, 150000, 200000, 250000, 300000, 400000, 500000, 600000}

// C236/C240 maintenance behavior follows the native C# quote logic, using
// the exact 56.7.15 disjointer.exj tables (SHA256 4728f396051a059e7ae223ee789990f3a7afdd94a2c269c418ddfea1832ad97a).
func QuoteExpertMachine567(before ExpertInitial, characterLevel byte, upgrade bool) (ExpertMachineQuote567, error) {
	var zero ExpertMachineQuote567
	if before.Type != 3 || before.Level == 0 || before.Level > uint32(len(expertRepair567)) || ExpertLevel567(before, characterLevel) == 0 {
		return zero, fmt.Errorf("invalid disassembler")
	}
	i := int(before.Level) - 1
	rule := expertRepair567[i]
	after := before
	if upgrade {
		if i+1 >= len(expertUpgrade567) || before.Endurance != rule[1] || before.Level >= ExpertLevel567(before, characterLevel) {
			return zero, fmt.Errorf("repair machine and reach next profession level first")
		}
		after.Level++
		after.Endurance = expertRepair567[i+1][1]
		return ExpertMachineQuote567{ProjectExpert567(after, characterLevel), expertUpgrade567[i+1]}, nil
	}
	if before.Endurance >= rule[1] {
		return zero, fmt.Errorf("machine needs no repair or endurance invalid")
	}
	after.Endurance = rule[1]
	cost := rule[0] - uint32(uint64(before.Endurance)*uint64(rule[0])/uint64(rule[1]))
	return ExpertMachineQuote567{ProjectExpert567(after, characterLevel), cost}, nil
}
