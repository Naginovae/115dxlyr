package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

// WeaponImprintRule567 is a sourced description only. In particular, the
// old 56.0 actor-state field and C2077 command are not assumed to carry over.
// Current 56.7.15 eligibility and cooldown come from PVF, independent of wire.
type WeaponImprintRule567 struct {
	Ticket          uint32
	ReplaceNameType string
	EffectAnimation string
	CooldownMS      uint32
	WeaponIDs       map[uint32]bool
}
type WeaponImprints567 map[uint32]WeaponImprintRule567

var imprintNames567 = map[uint32]string{
	490028417: "bakal", 490035586: "asrahan", 490038614: "artificialgod", 490040532: "delezie", 490043407: "michaela",
}

func imprintWeaponLists567(cells []pvf.Token) (map[uint32]map[uint32]bool, error) {
	out := make(map[uint32]map[uint32]bool)
	tag := func(i int, name string) bool {
		return i >= 0 && i < len(cells) && cells[i].Type == 3 && strings.EqualFold(cells[i].Text, name)
	}
	for i := 0; i < len(cells); i++ {
		if !tag(i, "[synonym imprint]") {
			continue
		}
		if i+6 >= len(cells) || !tag(i+1, "[type]") || cells[i+2].Type != 6 || !tag(i+3, "[item]") || cells[i+4].Type != 0 || cells[i+4].Value <= 0 || !tag(i+5, "[weapon list]") {
			return nil, fmt.Errorf("malformed weapon imprint group")
		}
		ticket := uint32(cells[i+4].Value)
		name, ok := imprintNames567[ticket]
		if !ok || name != cells[i+2].Text || out[ticket] != nil {
			return nil, fmt.Errorf("unrecognized or duplicate imprint group %d", ticket)
		}
		ids := make(map[uint32]bool)
		i += 6
		for i < len(cells) && !tag(i, "[/weapon list]") {
			if cells[i].Type != 0 || cells[i].Value <= 0 {
				return nil, fmt.Errorf("invalid imprint weapon id")
			}
			ids[uint32(cells[i].Value)] = true
			i++
		}
		if len(ids) == 0 || !tag(i, "[/weapon list]") || !tag(i+1, "[/synonym imprint]") {
			return nil, fmt.Errorf("unclosed or empty imprint group")
		}
		out[ticket] = ids
		i++
	}
	if len(out) != len(imprintNames567) {
		return nil, fmt.Errorf("incomplete 56.7 weapon imprint groups: %d", len(out))
	}
	return out, nil
}

// ImportWeaponImprints567 validates the five authored item definitions and
// their exact equipment lists. All current tickets are unlimited/reusable and
// have 86,400,000ms cooldown. No repair, consumption or fake success here.
func ImportWeaponImprints567(a *pvf.Archive) (WeaponImprints567, error) {
	if a == nil {
		return nil, fmt.Errorf("missing weapon imprint source")
	}
	cells, err := a.Tokens("etc/equipmentupgradesystem.etc")
	if err != nil {
		return nil, err
	}
	groups, err := imprintWeaponLists567(cells)
	if err != nil {
		return nil, err
	}
	raw, err := a.Tokens("list/stackable.lst")
	if err != nil {
		return nil, err
	}
	paths, err := IndexedPaths(raw)
	if err != nil {
		return nil, err
	}
	out := make(WeaponImprints567, len(groups))
	for id, weapons := range groups {
		s, err := ReadScript(a, paths[id])
		if err != nil {
			return nil, err
		}
		c := s.Cells
		action, stack, name, cool, ani := section(c, "[action type]"), section(c, "[stackable type]"), section(c, "[replace item name type]"), section(c, "[cool time]"), section(c, "[additional effect ani]")
		expected := imprintNames567[id]
		if expected == "artificialgod" {
			expected = "artificial god"
		}
		expected = "synonym imprint " + expected
		if len(action) != 3 || action[0].Type != 6 || action[0].Text != "[synonym imprint]" || action[1].Type != 0 || action[1].Value <= 0 || action[2].Type != 0 || action[2].Value <= 0 || len(stack) < 1 || stack[0].Type != 6 || stack[0].Text != "[unlimited waste]" || len(name) != 1 || name[0].Type != 6 || name[0].Text != expected || len(cool) != 1 || cool[0].Type != 0 || cool[0].Value != 86400000 {
			return nil, fmt.Errorf("unexpected current imprint ticket %d", id)
		}
		effect := ""
		if len(ani) != 0 {
			if len(ani) != 1 || ani[0].Type != 6 || ani[0].Text == "" {
				return nil, fmt.Errorf("invalid authored imprint animation %d", id)
			}
			effect = ani[0].Text
		}
		out[id] = WeaponImprintRule567{Ticket: id, ReplaceNameType: expected, EffectAnimation: effect, CooldownMS: uint32(cool[0].Value), WeaponIDs: weapons}
	}
	return out, nil
}

func (r WeaponImprintRule567) Eligible(item Item) bool {
	if r.Ticket == 0 || item.ID == 0 || item.Stackable || item.Kind != "[weapon]" && !(r.Ticket == 490028417 && item.Kind == "[amalgamation stone]" && r.WeaponIDs[item.ID]) {
		return false
	}
	name := section(item.Source.Cells, "[replace item name type]")
	return r.WeaponIDs[item.ID] || len(name) == 1 && name[0].Type == 6 && name[0].Text == r.ReplaceNameType
}
