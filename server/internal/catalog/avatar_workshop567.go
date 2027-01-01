package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"path"
	"strings"
)

type AvatarDisjointRules567 struct {
	Rolls map[int32][][5]int32
	Pools map[int32][]uint32
}

func ImportAvatarDisjoint567(a *pvf.Archive) (*AvatarDisjointRules567, error) {
	if a == nil {
		return nil, fmt.Errorf("missing avatar source")
	}
	tokens, e := a.Tokens("etc/emblem/avatardisjoint_chn.etc")
	if e != nil {
		return nil, e
	}
	if len(tokens) < 8 || tokens[0].Text != "[avatar disjoint info]" || tokens[len(tokens)-1].Text != "[/avatar disjoint info]" || (len(tokens)-2)%6 != 0 {
		return nil, fmt.Errorf("invalid avatar disjoint rows")
	}
	out := &AvatarDisjointRules567{map[int32][][5]int32{}, map[int32][]uint32{}}
	for i := 1; i < len(tokens)-1; i += 6 {
		var v [5]int32
		var sum int32
		grade := tokens[i].Value
		if tokens[i].Type != 0 || grade <= 0 {
			return nil, fmt.Errorf("invalid avatar grade")
		}
		for j := 0; j < 5; j++ {
			cell := tokens[i+j+1]
			if cell.Type != 0 || cell.Value < 0 {
				return nil, fmt.Errorf("invalid avatar odds")
			}
			v[j] = cell.Value
			sum += cell.Value
		}
		if sum != 100 {
			return nil, fmt.Errorf("avatar odds sum")
		}
		out.Rolls[grade] = append(out.Rolls[grade], v)
	}
	index, e := a.Tokens("etc/emblem/emblemlist_chn.lst")
	if e != nil {
		return nil, e
	}
	entries, e := ParseIndex(index)
	if e != nil {
		return nil, e
	}
	for _, tier := range []int32{2, 3, 4, 7, 8} {
		var f string
		for _, v := range entries {
			if v.ID == uint32(tier) {
				f = v.Path
			}
		}
		if f == "" || path.Base(f) != f {
			return nil, fmt.Errorf("invalid emblem list")
		}
		cells, e := a.Tokens("etc/emblem/" + f)
		if e != nil {
			return nil, e
		}
		groups, e := textBlocks(cells, "group")
		if e != nil {
			return nil, e
		}
		seen := map[uint32]bool{}
		for _, g := range groups {
			grow := section(g, "[grow type]")
			if len(grow) != 0 && (len(grow) != 2 || grow[0].Text != "common" || grow[1].Value != 0) {
				continue
			}
			items, e := textSingleBlock(g, "item list")
			if e != nil {
				return nil, e
			}
			for _, t := range items {
				if t.Type != 0 || t.Value <= 0 {
					return nil, fmt.Errorf("invalid common emblem")
				}
				id := uint32(t.Value)
				if !seen[id] {
					out.Pools[tier] = append(out.Pools[tier], id)
					seen[id] = true
				}
			}
		}
		if len(out.Pools[tier]) == 0 {
			return nil, fmt.Errorf("empty common emblem pool")
		}
	}
	return out, nil
}

type AvatarRecastTarget567 struct {
	Item   uint32
	Weight int
}
type AvatarRecastPart567 struct {
	Grade        int32
	Clone        uint32
	Alternatives []AvatarRecastTarget567
	Options      map[uint16]bool
}
type AvatarRecastRules567 struct {
	Jobs    map[string]map[string]AvatarRecastPart567
	Missing int
}

func ImportAvatarRecast567(a *pvf.Archive, gear *PVFEquipmentLookup) (*AvatarRecastRules567, error) {
	if a == nil || gear == nil {
		return nil, fmt.Errorf("avatar recast source unavailable")
	}
	index, e := a.Tokens("etc/conversionavatar.etc")
	if e != nil {
		return nil, e
	}
	entries, e := ParseIndex(index)
	if e != nil {
		return nil, e
	}
	out := &AvatarRecastRules567{Jobs: map[string]map[string]AvatarRecastPart567{}}
	for _, entry := range entries {
		if path.Base(entry.Path) != entry.Path {
			return nil, fmt.Errorf("avatar source path")
		}
		c, e := a.Tokens("etc/" + entry.Path)
		if e != nil {
			return nil, e
		}
		job, g := section(c, "[character type]"), section(c, "[grade]")
		if len(job) != 1 || job[0].Type != 6 || len(g) != 1 || g[0].Type != 0 || g[0].Value != 3 {
			return nil, fmt.Errorf("avatar recast job or grade")
		}
		name := job[0].Text
		if out.Jobs[name] != nil {
			return nil, fmt.Errorf("duplicate recast job")
		}
		m := map[string]AvatarRecastPart567{}
		for _, tag := range c {
			if tag.Type != 3 || !strings.HasSuffix(tag.Text, " avatar]") || strings.HasPrefix(tag.Text, "[/") {
				continue
			}
			partKind := tag.Text
			if partKind == "[neck avatar]" {
				partKind = "[breast avatar]"
			}
			if partKind == "[belt avatar]" {
				partKind = "[waist avatar]"
			}
			if _, ok := m[partKind]; ok {
				return nil, fmt.Errorf("duplicated part")
			}
			tokens := section(c, tag.Text)
			if len(tokens) < 3 || len(tokens)%2 != 1 {
				return nil, fmt.Errorf("invalid recast list")
			}
			for _, v := range tokens {
				if v.Type != 0 || v.Value <= 0 {
					return nil, fmt.Errorf("invalid recast value")
				}
			}
			p := AvatarRecastPart567{Grade: 3, Clone: uint32(tokens[0].Value), Options: map[uint16]bool{}}
			check := func(id uint32, clone bool) ([]uint16, bool, error) {
				v, ok := gear.Item(id)
				if !ok {
					return nil, false, nil
				}
				grade := section(v.Source.Cells, "[grade]")
				allowed := false
				for _, x := range section(v.Source.Cells, "[usable job]") {
					if x.Text == name {
						allowed = true
					}
				}
				clear := false
				for _, x := range section(v.Source.Cells, "[item category]") {
					if x.Text == "clear avatar" {
						clear = true
					}
				}
				if v.Kind != partKind || !allowed || len(grade) != 1 || grade[0].Value != 3 || clear != clone {
					return nil, false, fmt.Errorf("incompatible recast target %d", id)
				}
				opts, e := gear.AvatarOptions(v)
				return opts, true, e
			}
			opts, ok, e := check(p.Clone, true)
			if e != nil || !ok {
				return nil, fmt.Errorf("missing clone %d: %v", p.Clone, e)
			}
			for _, v := range opts {
				if v <= 255 {
					p.Options[v] = true
				}
			}
			for i := 1; i < len(tokens); i += 2 {
				id := uint32(tokens[i].Value)
				options, ok, e := check(id, false)
				if e != nil {
					return nil, e
				}
				if !ok {
					out.Missing++
					continue
				}
				p.Alternatives = append(p.Alternatives, AvatarRecastTarget567{id, int(tokens[i+1].Value)})
				for v := range p.Options {
					match := false
					for _, x := range options {
						if x == v {
							match = true
						}
					}
					if !match {
						delete(p.Options, v)
					}
				}
			}
			if len(p.Options) == 0 {
				return nil, fmt.Errorf("missing common recast options %s %s", name, tag.Text)
			}
			m[partKind] = p
		}
		if len(m) == 0 {
			return nil, fmt.Errorf("missing recast parts")
		}
		out.Jobs[name] = m
	}
	return out, nil
}

// Resolve the actual inline source/destination pairs or reference-group
// mapping without accepting arbitrary client-selected replacement templates.
func AvatarConversion567(a *pvf.Archive, gear *PVFEquipmentLookup, ticket, target Item) (Item, error) {
	var empty Item
	cells := section(ticket.Source.Cells, "[action type]")
	if len(cells) == 0 || cells[0].Text != "[change avatar]" {
		return empty, fmt.Errorf("not avatar conversion")
	}
	var replace uint32
	if len(cells) > 1 && (len(cells)-1)%4 == 0 {
		for i := 1; i < len(cells); i += 4 {
			if cells[i].Type != 0 || cells[i+1].Type != 0 || cells[i].Value <= 0 || cells[i+1].Value <= 0 {
				return empty, fmt.Errorf("invalid inline conversion")
			}
			if uint32(cells[i].Value) == target.ID {
				v := uint32(cells[i+1].Value)
				if replace != 0 && replace != v {
					return empty, fmt.Errorf("ambiguous correction")
				}
				replace = v
			}
		}
	} else if len(cells) == 1 {
		data := section(ticket.Source.Cells, "[int data]")
		group := section(ticket.Source.Cells, "[group]")
		if len(data) == 0 || data[0].Type != 0 || len(group) != 1 || group[0].Type != 0 {
			return empty, fmt.Errorf("group selector unavailable")
		}
		switch data[0].Value {
		case 9996, 9997, 9998, 10000:
		default:
			return empty, fmt.Errorf("no conversion reference")
		}
		ref, e := a.Tokens("etc/changeavatarreference.etc")
		if e != nil {
			return empty, e
		}
		groups, e := textBlocks(ref, "group")
		if e != nil {
			return empty, e
		}
		for _, row := range groups {
			idx := section(row, "[group index]")
			if len(idx) != 1 || idx[0].Value != group[0].Value {
				continue
			}
			cond, rar := section(row, "[group condition]"), section(target.Source.Cells, "[rarity]")
			if len(cond) != 1 || len(rar) != 1 || cond[0].Value < 0 || cond[0].Value > 3 {
				return empty, fmt.Errorf("bad avatar conversion condition")
			}
			c := cond[0].Value
			expected := int32(2)
			if c >= 2 {
				expected = 3
			}
			clear := false
			for _, v := range section(target.Source.Cells, "[item category]") {
				if v.Text == "clear avatar" {
					clear = true
				}
			}
			if rar[0].Value != expected || clear != (c == 1 || c == 3) {
				return empty, fmt.Errorf("avatar outside conversion group")
			}
			fit := false
			for _, v := range section(row, "[equipment type]") {
				if v.Text == target.Kind {
					fit = true
				}
			}
			if !fit {
				return empty, fmt.Errorf("avatar part not eligible")
			}
			reject := section(row, "[avatar func filter]")
			current := section(target.Source.Cells, "[avatar func filter]")
			if len(reject) == 1 && len(current) == 1 && reject[0].Value != -1 && reject[0].Value == current[0].Value {
				return empty, fmt.Errorf("avatar filter rejects conversion")
			}
			for _, v := range section(row, "[change list]") {
				if v.Type != 0 || v.Value <= 0 {
					continue
				}
				candidate, ok := gear.Item(uint32(v.Value))
				if !ok || candidate.Kind != target.Kind {
					continue
				}
				overlap := false
				for _, a := range section(target.Source.Cells, "[usable job]") {
					for _, b := range section(candidate.Source.Cells, "[usable job]") {
						if a.Text == b.Text {
							overlap = true
						}
					}
				}
				if overlap {
					if replace != 0 && replace != candidate.ID {
						return empty, fmt.Errorf("ambiguous job conversion")
					}
					replace = candidate.ID
				}
			}
		}
	}
	if replace == 0 {
		return empty, fmt.Errorf("no source-specific conversion")
	}
	dst, ok := gear.Item(replace)
	if !ok || dst.Kind != target.Kind {
		return empty, fmt.Errorf("replacement unavailable or incompatible")
	}
	return dst, nil
}
