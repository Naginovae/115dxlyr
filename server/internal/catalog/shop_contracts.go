package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// Only the four account services awarded by the CN shop contract boxes.
// Other premium types include unrelated paid services with different rules.
const (
	ContractEquipment byte = 22
	ContractSkill     byte = 27
	ContractGrowth    byte = 84
	ContractCube      byte = 97
)

type ShopContract struct {
	Type    byte
	Seconds int64
}

type ShopContracts struct {
	ByItem          map[uint32]ShopContract
	GrowthPercent   int
	SkillLevels     int
	EquipmentLevels map[int]int
}

// The [target item] gets the section's own [term], not the last child
// duration. Minute and restriction flags apply only to the current child.
func ImportShopContracts(a *pvf.Archive) (ShopContracts, error) {
	script, err := ResolveScript(a, "etc/premiumlist_new.etc")
	if err != nil {
		return ShopContracts{}, err
	}
	return parseShopContracts(script.Cells)
}

func parseShopContracts(cells []pvf.Token) (ShopContracts, error) {
	result := ShopContracts{ByItem: map[uint32]ShopContract{}, EquipmentLevels: map[int]int{}}
	var kind byte
	var target, child uint32
	var days, term int64
	var minute, restricted bool
	var conflict error
	add := func(id uint32, seconds int64) {
		if kind == 0 || id == 0 || seconds <= 0 {
			return
		}
		row := ShopContract{kind, seconds}
		if old, ok := result.ByItem[id]; ok && old != row {
			conflict = fmt.Errorf("conflicting premium rules for %d", id)
			return
		}
		result.ByItem[id] = row
	}
	flushChild := func() {
		unit := int64(86400)
		if minute {
			unit = 60
		}
		if !restricted {
			add(child, term*unit)
		}
		child, term, minute, restricted = 0, 0, false, false
	}
	flushType := func() { flushChild(); add(target, days*86400); target, days, kind = 0, 0, 0 }
	num := func(i int) int {
		if i >= len(cells) || cells[i].Type != 0 || cells[i].Value < 0 {
			return 0
		}
		return int(cells[i].Value)
	}
	for i, c := range cells {
		if c.Type != 3 {
			continue
		}
		v := num(i + 1)
		switch c.Text {
		case "[type]", "[/type]":
			flushType()
			if c.Text == "[type]" {
				switch v {
				case int(ContractGrowth), int(ContractSkill), int(ContractEquipment), int(ContractCube):
					kind = byte(v)
				}
			}
		case "[target item]":
			target = uint32(v)
		case "[item]", "[/item]":
			flushChild()
			if c.Text == "[item]" {
				child = uint32(v)
			}
		case "[term]":
			if child != 0 {
				term = int64(v)
			} else {
				days = int64(v)
			}
		case "[is term unit minute]":
			minute = v != 0
		case "[restrict]":
			restricted = v != 0
		case "[bonus exp]":
			if kind == ContractGrowth && v <= 1000 {
				result.GrowthPercent = v
			}
		case "[over skill]":
			if kind == ContractSkill && v <= 115 {
				result.SkillLevels = v
			}
		case "[over equipinfo]":
			if kind == ContractEquipment && v <= 32 && i+1+2*v < len(cells) {
				for j := 0; j < v; j++ {
					if n := num(i + 3 + 2*j); n > 0 && n <= 115 {
						result.EquipmentLevels[num(i+2+2*j)] = n
					}
				}
			}
		}
	}
	flushType()
	return result, conflict
}
