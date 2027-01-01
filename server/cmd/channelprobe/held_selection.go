package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"strings"
)

// These source-verified held selectors have plain selection rows, but their
// metadata and reward type differ from the original generic selection boxes.
// Never use this path for an unknown source.
func heldSelectionKind(id uint32) bool {
	switch id {
	case 490043200, 490043204, 490043206, 490709029, 490709030, 490719149, 490720121:
		return true
	}
	return false
}

func parseHeldSelection(box catalog.Item) (singleSelection, error) {
	var empty singleSelection
	id := box.ID
	var path string
	var shape []int32
	n, rows, mode := 0, 0, int32(1)
	subgroup := "[equipment]"
	switch id {
	case 490043200:
		path = "stackable/490043001/chn_490043200.stk"
		shape = []int32{1, 12}
		n, rows = 12, 11
	case 490043204, 490043206:
		path = fmt.Sprintf("stackable/490043001/chn_%d.stk", id)
		shape = []int32{0}
		n, rows = 1, 12
	case 490709029, 490709030:
		path = fmt.Sprintf("stackable/cash/chn_%d.stk", id)
		n, rows, mode = 1, 1, 0
		subgroup = "[avatar]"
		if id == 490709029 {
			shape = []int32{1, 0}
		}
	case 490719149:
		path = "stackable/cash/chn_490719149.stk"
		shape = []int32{1, 5}
		n, rows = 5, 1
		subgroup = "[etc]"
	case 490720121:
		path = "stackable/cash/chn_490720121.stk"
		shape = []int32{2, 18, 5}
		n, rows = 67, 11
	default:
		return empty, fmt.Errorf("invalid held selector")
	}
	if box.Source.Path != path || !box.Stackable || box.Kind != "[booster selection]" || box.MinimumLevel != 1 {
		return empty, fmt.Errorf("held selector identity mismatch")
	}
	s := box.Source
	s.Cells = nil
	raw := box.Source.Cells
	seen := map[string]bool{}
	groups := 0
	nums := func(v []pvf.Token, w ...int32) bool {
		if len(v) != len(w) {
			return false
		}
		for i, x := range w {
			if v[i].Type != 0 || v[i].Value != x {
				return false
			}
		}
		return true
	}
	for i := 0; i < len(raw); {
		start := i
		if raw[i].Type != 3 {
			return empty, fmt.Errorf("invalid held selector field")
		}
		k := raw[i].Text
		i++
		for i < len(raw) && raw[i].Type != 3 {
			i++
		}
		v := raw[start+1 : i]
		if k == "[booster select category]" {
			width := 1
			if id == 490720121 {
				width = 5
			}
			if !nums(v, int32(groups/width), int32(groups%width)) {
				return empty, fmt.Errorf("invalid held selector coordinates")
			}
			groups++
			if id == 490720121 && i < len(raw) && raw[i].Text == "[/booster select category]" {
				i++
				continue
			}
		}
		valid := false
		keep := false
		switch k {
		case "[booster category num]":
			valid = shape != nil && nums(v, shape...)
			keep = true
		case "[booster selection num]":
			valid = id != 490709030 && nums(v, mode)
			keep = true
		case "[check inven slot]", "[zero price]":
			valid = (id == 490043200 || id == 490720121) && len(v) == 0
		case "[ban tradable soul by disjoint]":
			valid = id == 490043200 && len(v) == 0
		case "[default select auto job and growType]":
			valid = (id == 490719149 || id == 490720121) && nums(v, 1)
			keep = true
		case "[usable job]":
			if id == 490709029 || id == 490709030 {
				valid = len(v) == 2 && v[0].Type == 6 && v[0].Text == "[swordman]" && v[1].Type == 6 && v[1].Text == "[demonic swordman]"
				if valid {
					s.Cells = append(s.Cells, raw[start], pvf.Token{Type: 6, Text: "[all]"})
				}
			} else {
				valid = len(v) == 1 && v[0].Type == 6 && v[0].Text == "[all]"
				keep = true
			}
		case "[possible job and grow type]":
			valid = id == 490719149 && len(v) == 10
			pairs := []string{"[priest]", "[at priest]", "[mage]", "[archer]", "[at gunner]"}
			growth := []int32{1, 1, 5, 1, 5}
			if valid {
				for j, job := range pairs {
					if v[j*2].Type != 6 || v[j*2].Text != job || v[j*2+1].Type != 0 || v[j*2+1].Value != growth[j] {
						valid = false
					}
				}
			}
		case "[/possible job and grow type]":
			valid = id == 490719149 && seen["[possible job and grow type]"] && len(v) == 0
		default:
			s.Cells = append(s.Cells, raw[start:i]...)
			continue
		}
		if !valid || seen[k] {
			return empty, fmt.Errorf("unsupported held selector condition %s", k)
		}
		seen[k] = true
		if keep {
			s.Cells = append(s.Cells, raw[start:i]...)
		}
	}
	if !seen["[usable job]"] || seen["[booster category num]"] != (shape != nil) || seen["[booster selection num]"] != (id != 490709030) ||
		seen["[check inven slot]"] != (id == 490043200 || id == 490720121) || seen["[zero price]"] != (id == 490043200 || id == 490720121) || seen["[ban tradable soul by disjoint]"] != (id == 490043200) ||
		seen["[default select auto job and growType]"] != (id == 490719149 || id == 490720121) ||
		seen["[possible job and grow type]"] != (id == 490719149) || seen["[/possible job and grow type]"] != (id == 490719149) ||
		(id == 490720121 && groups != 90) || (id != 490720121 && groups != n) {
		return empty, fmt.Errorf("incomplete held selector metadata")
	}
	if id == 490709030 {
		s.Cells = append(s.Cells, pvf.Token{Type: 3, Text: "[booster selection num]"}, pvf.Token{Type: 0, Value: 0})
	}
	plan, e := parseSingleSelection(s)
	if e != nil {
		return empty, e
	}
	if len(plan.groups) != n || plan.mode != mode {
		return empty, fmt.Errorf("held selector row count mismatch")
	}
	for _, g := range plan.groups {
		if g.Group != subgroup || len(g.Rows) != rows {
			return empty, fmt.Errorf("invalid held selector group")
		}
		for _, r := range g.Rows {
			if r[1] != 1 {
				return empty, fmt.Errorf("unsupported held selector reward quantity")
			}
		}
	}
	plan.boundSoul = id == 490043200
	return plan, nil
}

func heldEquipmentReward(id uint32, g catalog.BoxChoice, ordinal int, def catalog.Item) error {
	want := ""
	level := int32(115)
	kinds := []string{"[coat]", "[pants]", "[shoulder]", "[waist]", "[shoes]", "[amulet]", "[wrist]", "[ring]", "[support]", "[magic stone]", "[earring]"}
	switch id {
	case 490043200, 490720121:
		if ordinal < 0 || ordinal >= len(kinds) {
			return fmt.Errorf("invalid held selector ordinal")
		}
		want = kinds[ordinal]
		if id == 490720121 {
			level = 100
		}
	case 490043204:
		want = "[primer]"
	case 490043206:
		want = "[oath]"
	default:
		return nil
	}
	if def.Kind != want || def.Stackable || def.MinimumLevel != level {
		return fmt.Errorf("wrong held selector equipment type")
	}
	_ = g
	return nil
}

func (src selectionSource) heldSelectionRole(role characters.Role, template, chosen uint32) error {
	switch template {
	case 490720121, 490709029, 490709030, 490719149:
	default:
		return nil
	}
	job, e := src.tickets.SelectionProfessionJob(role.Profession)
	if e != nil {
		return e
	}
	if template == 490719149 {
		// Verified by etc/randomtitleenchant.etc, each authored reward's actual pool
		// (40018 mage, 40019 priest, 40057 at priest,40066 archer,40071 at gunner).
		// The allowed growths are from the box's [possible job and grow type].
		expected := map[uint32]struct {
			job    string
			growth byte
			pool   int32
		}{
			490719095: {"[mage]", 5, 40018}, 490719097: {"[priest]", 1, 40019},
			490719131: {"[at priest]", 1, 40057}, 490719141: {"[archer]", 1, 40066},
			490719200: {"[at gunner]", 5, 40071},
		}
		match, ok := expected[chosen]
		def, found := src.tickets.StackableDef(chosen)
		pool := catalog.SectionTokens(def.Source, "[random title enchant]")
		if !ok || !found || len(pool) != 1 || pool[0].Type != 0 || pool[0].Value != match.pool ||
			job != match.job || role.Growth != match.growth {
			return fmt.Errorf("wrong support title selector profession")
		}
		return nil
	}
	def, ok := src.equipment.Item(chosen)
	if !ok {
		return fmt.Errorf("missing held selector reward")
	}
	jobs := catalog.SectionTokens(def.Source, "[usable job]")
	allowed := false
	for _, v := range jobs {
		if v.Type != 6 {
			return fmt.Errorf("invalid reward job")
		}
		allowed = allowed || strings.EqualFold(v.Text, job)
	}
	if !allowed {
		return fmt.Errorf("wrong held selector reward profession")
	}
	if template == 490720121 {
		grow := catalog.SectionTokens(def.Source, "[useable growtype]")
		if len(grow) != 1 || grow[0].Type != 0 || grow[0].Value != int32(role.Growth) {
			return fmt.Errorf("wrong held selector growth")
		}
	} else if job != "[swordman]" && job != "[demonic swordman]" {
		return fmt.Errorf("wrong limited avatar profession")
	}
	return nil
}

// A fixed singleton avatar may still carry the native Cera Choice record.
// Old PackageOpenCn115.ParseSelection: one option row is (u32 item,u8
// option), followed by a zero terminator and eight-byte alignment. The two
// actual source items have only option 0, so no invented option is accepted.
func heldFixedAvatarSelection(id uint32) bool { return id == 490709029 || id == 490709030 }

func normalizeHeldFixedAvatar(p []byte) ([]byte, error) {
	if len(p) == 16 {
		return p, nil
	}
	if len(p) != 24 || p[12] != 1 || binary.LittleEndian.Uint32(p[13:17]) != binary.LittleEndian.Uint32(p[8:12]) || p[17] != 0 {
		return nil, fmt.Errorf("invalid fixed avatar option")
	}
	for _, b := range p[18:] {
		if b != 0 {
			return nil, fmt.Errorf("invalid fixed avatar option padding")
		}
	}
	out := make([]byte, 16)
	copy(out, p[:12])
	return out, nil
}
