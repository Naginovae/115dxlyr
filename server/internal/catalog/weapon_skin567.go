package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

// WeaponSkinEligible567 uses the current character and equipment scripts, not
// a hard-coded profession list. The subtype table contains (subtype, skill)
// pairs. A value -1 means no prerequisite. The skin's own job and skill
// constraints are checked as well. Cosmetic appearance intentionally does
// not apply the source weapon's attack, rarity or level requirement.
func (p Profession) WeaponSkinEligible567(item Item, growth byte, learned map[uint16]byte) bool {
	if item.ID == 0 || item.ID == ^uint32(0) || item.Stackable || item.Kind != "[weapon]" || p.Job == "" {
		return false
	}
	c := item.Source.Cells
	jobs := section(c, "[usable job]")
	matching := false
	for _, t := range jobs {
		if t.Type != 6 {
			return false
		}
		matching = matching || strings.EqualFold(t.Text, p.Job) || strings.EqualFold(t.Text, "[all]")
	}
	if !matching {
		return false
	}
	sub := section(c, "[sub type]")
	if len(sub) != 1 || sub[0].Type != 0 || sub[0].Value < 0 {
		return false
	}
	if !weaponSubtype567(p.Source.Cells, growth, sub[0].Value, learned) {
		return false
	}
	if req := section(c, "[required skill]"); len(req) != 0 {
		if len(req) != 1 || req[0].Type != 0 || !weaponSkill567(req[0].Value, learned) {
			return false
		}
	}
	if req := section(c, "[required job skill]"); len(req) != 0 {
		if len(req)%2 != 0 {
			return false
		}
		for i := 0; i < len(req); i += 2 {
			if req[i].Type != 6 || req[i+1].Type != 0 {
				return false
			}
			if strings.EqualFold(req[i].Text, p.Job) && !weaponSkill567(req[i+1].Value, learned) {
				return false
			}
		}
	}
	return true
}

func weaponSkill567(id int32, learned map[uint16]byte) bool {
	return id == -1 || id > 0 && id <= 65535 && learned[uint16(id)] > 0
}
func weaponSubtype567(cells []pvf.Token, growth byte, subtype int32, learned map[uint16]byte) bool {
	tag := fmt.Sprintf("[growtype %d]", int(growth)+1)
	for i, t := range cells {
		if t.Type != 3 || !strings.EqualFold(t.Text, tag) {
			continue
		}
		end := len(cells)
		for j := i + 1; j < len(cells); j++ {
			if cells[j].Type == 3 && strings.HasPrefix(strings.ToLower(cells[j].Text), "[growtype ") {
				end = j
				break
			}
		}
		rows := section(cells[i+1:end], "[usable weapon sub type]")
		if len(rows) == 0 || len(rows)%2 != 0 {
			return false
		}
		found := false
		for j := 0; j < len(rows); j += 2 {
			if rows[j].Type != 0 || rows[j+1].Type != 0 {
				return false
			}
			if rows[j].Value == subtype {
				if found || !weaponSkill567(rows[j+1].Value, learned) {
					return false
				}
				found = true
			}
		}
		return found
	}
	return false
}
