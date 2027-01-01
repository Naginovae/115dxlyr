package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"sort"
)

const CubeContractPremium byte = 97

type CubeContractChoice struct {
	Material, Equipment, Count uint32
	Interval, Duration         uint32
}
type CubeContractCatalog struct {
	Choices        []CubeContractChoice
	Cooldown       uint32
	DungeonChanges uint32
}

func ImportCubeContract(a *pvf.Archive) (*CubeContractCatalog, error) {
	if a == nil {
		return nil, fmt.Errorf("cube contract source absent")
	}
	c, e := a.Tokens("etc/premiumserviceeffect.etc")
	if e != nil {
		return nil, e
	}
	start, end := -1, -1
	for i := 0; i+1 < len(c); i++ {
		if c[i].Type == 3 && c[i].Text == "[type]" && c[i+1].Type == 0 && c[i+1].Value == 97 {
			start = i
			for j := i + 2; j < len(c); j++ {
				if c[j].Type == 3 && c[j].Text == "[/premium service]" {
					end = j
					break
				}
			}
			break
		}
	}
	if start < 0 || end <= start {
		return nil, fmt.Errorf("premium97 cube source absent")
	}
	b := c[start:end]
	cd, _, ok := ordinarySingleInt(b, "[cooldown time]")
	changes, _, ok2 := ordinarySingleInt(b, "[changable count at dungeon module]")
	if !ok || !ok2 || cd < 0 || changes < 0 || cd > 2147483647 || changes > 255 {
		return nil, fmt.Errorf("invalid cube contract selection rules")
	}
	out := &CubeContractCatalog{Cooldown: uint32(cd), DungeonChanges: uint32(changes)}
	list := section(b, "[add selectAble equipment list]")
	if len(list) == 0 || len(list)%2 != 0 || len(list) > 510 {
		return nil, fmt.Errorf("invalid cube effect list")
	}
	eq, e := ordinaryIndexedPaths(a, "list/equipment.lst")
	if e != nil {
		return nil, e
	}
	seen := map[uint32]bool{}
	for i := 0; i < len(list); i += 2 {
		if list[i].Type != 0 || list[i+1].Type != 0 || list[i].Value <= 0 || list[i+1].Value <= 0 {
			return nil, fmt.Errorf("invalid cube source entry")
		}
		material, equip := uint32(list[i].Value), uint32(list[i+1].Value)
		if _, ok := SharedMaterialSlot(material); !ok || seen[material] {
			return nil, fmt.Errorf("invalid cube material %d", material)
		}
		seen[material] = true
		src, e := a.Tokens(eq[equip])
		if e != nil {
			return nil, e
		}
		need := section(src, "[consume item]")
		interval, _, ok := ordinarySingleInt(src, "[cooltime]")
		duration, _, ok2 := ordinarySingleInt(src, "[duration]")
		if len(need) != 2 || need[0].Type != 0 || uint32(need[0].Value) != material || need[1].Type != 0 || need[1].Value <= 0 || !ok || !ok2 || interval <= 0 || duration <= 0 {
			return nil, fmt.Errorf("invalid cube effect %d", equip)
		}
		out.Choices = append(out.Choices, CubeContractChoice{material, equip, uint32(need[1].Value), uint32(interval), uint32(duration)})
	}
	sort.Slice(out.Choices, func(i, j int) bool { return out.Choices[i].Material < out.Choices[j].Material })
	return out, nil
}
func (c *CubeContractCatalog) Choice(selection byte) (CubeContractChoice, bool) {
	if c == nil || int(selection) >= len(c.Choices) {
		return CubeContractChoice{}, false
	}
	return c.Choices[selection], true
}
