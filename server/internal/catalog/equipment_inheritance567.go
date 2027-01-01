package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"slices"
	"strings"
)

type InheritanceRange567 struct {
	Minimum, Maximum int32
	Rarities         []int32
}
type Inheritance567 struct {
	Payments map[uint32]uint32
	Ranges   []InheritanceRange567
}

func ImportInheritance567(a *pvf.Archive) (Inheritance567, error) {
	s, e := ReadScript(a, "etc/equipmentupgradesystem.etc")
	if e != nil {
		return Inheritance567{}, e
	}
	return ParseInheritance567(s.Cells)
}
func ParseInheritance567(cells []pvf.Token) (Inheritance567, error) {
	var out Inheritance567
	start, end := -1, -1
	for i, t := range cells {
		if t.Type != 3 {
			continue
		}
		if t.Text == "[equip carving]" {
			if start >= 0 {
				return out, fmt.Errorf("ambiguous carving block")
			}
			start = i + 1
		}
		if t.Text == "[/equip carving]" {
			end = i
		}
	}
	if start < 0 || end < start {
		return out, fmt.Errorf("missing carving block")
	}
	block := cells[start:end]
	out.Payments = map[uint32]uint32{}
	rows := sectionCellGroups(block, "[material]")
	if len(rows) != 1 || len(rows[0]) == 0 || len(rows[0])%2 != 0 {
		return out, fmt.Errorf("invalid carving material")
	}
	for i := 0; i < len(rows[0]); i += 2 {
		a, b := rows[0][i], rows[0][i+1]
		if a.Type != 0 || b.Type != 0 || a.Value < 0 || b.Value <= 0 || out.Payments[uint32(a.Value)] != 0 {
			return out, fmt.Errorf("invalid carving material row")
		}
		out.Payments[uint32(a.Value)] = uint32(b.Value)
	}
	for i, t := range block {
		if t.Type != 3 || t.Text != "[level range]" {
			continue
		}
		j := i + 1
		for j < len(block) && !(block[j].Type == 3 && block[j].Text == "[/level range]") {
			j++
		}
		if j == len(block) {
			return out, fmt.Errorf("unclosed carving range")
		}
		level := section(block[i+1:j], "[level]")
		rarity := section(block[i+1:j], "[rarity]")
		if len(level) != 2 || level[0].Type != 0 || level[1].Type != 0 || level[0].Value < 1 || level[1].Value < level[0].Value || len(rarity) == 0 {
			return out, fmt.Errorf("invalid carving range")
		}
		r := InheritanceRange567{Minimum: level[0].Value, Maximum: level[1].Value}
		for _, x := range rarity {
			if x.Type != 0 || x.Value < 0 || slices.Contains(r.Rarities, x.Value) {
				return out, fmt.Errorf("invalid carving rarity")
			}
			r.Rarities = append(r.Rarities, x.Value)
		}
		out.Ranges = append(out.Ranges, r)
	}
	if len(out.Ranges) == 0 {
		return out, fmt.Errorf("empty carving ranges")
	}
	return out, nil
}
func (r Inheritance567) RequireItem(d Item) error {
	if !upgradeEquipmentTypes[d.Kind] {
		return fmt.Errorf("unsupported inheritance part")
	}
	rarity := section(d.Source.Cells, "[rarity]")
	if len(rarity) != 1 || rarity[0].Type != 0 {
		return fmt.Errorf("missing inheritance rarity")
	}
	ok := false
	for _, v := range r.Ranges {
		if d.MinimumLevel >= v.Minimum && d.MinimumLevel <= v.Maximum && slices.Contains(v.Rarities, rarity[0].Value) {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("equipment outside inheritance ranges")
	}
	attach := section(d.Source.Cells, "[attach type]")
	if len(attach) != 1 || attach[0].Type != 6 || attach[0].Text == "[trade]" || attach[0].Text == "[sealing]" {
		return fmt.Errorf("tradable or sealed equipment")
	}
	for _, t := range section(d.Source.Cells, "[impossible contents]") {
		if t.Type == 6 && slices.Contains([]string{"succession", "upgrade", "amplify upgrade", "separate upgrade", "enchant upgrade"}, strings.ToLower(t.Text)) {
			return fmt.Errorf("source disallows inheritance")
		}
	}
	return nil
}
func (r Inheritance567) RequirePair(a, b Item, c Starter) error {
	if e := r.RequireItem(a); e != nil {
		return e
	}
	if e := r.RequireItem(b); e != nil {
		return e
	}
	if a.Kind != b.Kind {
		return fmt.Errorf("inheritance requires same part")
	}
	if a.Kind == "[weapon]" {
		first := func(item Item) int {
			out := 18
			for _, token := range section(item.Source.Cells, "[usable job]") {
				for _, p := range c.Professions {
					if token.Type == 6 && token.Text == p.Job && int(p.ID) < out {
						out = int(p.ID)
					}
				}
			}
			return out
		}
		aj, bj := first(a), first(b)
		if aj == 18 || bj == 18 || aj != bj {
			return fmt.Errorf("weapon inheritance job mismatch")
		}
	}
	return nil
}
