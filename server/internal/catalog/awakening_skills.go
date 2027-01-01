package catalog

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"dnflocal/internal/pvf"
)

// A profession file numbers [growtype N] from one. The character and the
// per-skill cap columns use zero-based growth (including the two extra jobs).
func (p Profession) awakeningBranch(growth, stage byte) ([]pvf.Token, bool) {
	src := p.Source.Cells
	limit := section(src, "[max grow count]")
	if growth >= 6 || stage == 0 || stage > 3 || len(limit) != 1 || limit[0].Type != 0 || int32(growth) > limit[0].Value {
		return nil, false
	}
	tag := "[growtype " + strconv.Itoa(int(growth)+1) + "]"
	begin, end := -1, len(src)
	have := 0
	for i, t := range src {
		if t.Type != 3 {
			continue
		}
		if strings.HasPrefix(t.Text, "[growtype ") && strings.HasSuffix(t.Text, "]") {
			if _, err := strconv.Atoi(t.Text[len("[growtype ") : len(t.Text)-1]); err == nil {
				if begin >= 0 {
					end = i
					break
				}
				if t.Text == tag {
					begin = i + 1
				}
			}
		}
		if begin >= 0 {
			switch t.Text {
			case "[awakening 1]", "[awakening 2]", "[awakening 3]":
				have++
				if int(t.Text[len("[awakening ")]-'0') != have {
					return nil, false
				}
				if have > int(stage) {
					end = i
					break
				}
			}
			if i == end {
				break
			}
		}
	}
	if begin < 0 || have < int(stage) {
		return nil, false
	}
	return src[begin:end], true
}

func (p Profession) SupportsAwakening(growth, stage byte) bool {
	_, ok := p.awakeningBranch(growth, stage)
	return ok
}

// RetiredAwakeningSkill recognizes paid, temporary second-stage skills only.
// Missing caps or an unknown rule must never cause an existing rank to be
// dropped. The caller also checks that the stored purchase actually spent SP.
func (p Profession) RetiredAwakeningSkill(id uint16, growth, before, after byte) bool {
	if before != 2 || after != 3 || growth >= 6 || id == 0 {
		return false
	}
	def, ok := p.SkillDefinitions[id]
	if !ok {
		return false
	}
	cells := def.Cells
	for _, tag := range []string{"[fixed level skill]", "[expert skill]", "[custom over icon]"} {
		if section(cells, tag) != nil {
			return false
		}
	}
	// Require the full source matrix and explicit zeroes in every other
	// stage. A missing or disabled row is not evidence of retirement.
	matrix := sectionCellGroups(cells, "[awakening maximum level]")
	base := sectionCellGroups(cells, "[growtype maximum level]")
	if len(matrix) != 1 || len(matrix[0]) != 18 || len(base) != 1 || len(base[0]) != 6 || base[0][growth].Value != 0 ||
		matrix[0][growth].Value != 0 || matrix[0][6+growth].Value <= 0 || matrix[0][12+growth].Value != 0 {
		return false
	}
	for _, row := range [][]pvf.Token{matrix[0], base[0]} {
		for _, v := range row {
			if v.Type != 0 || v.Value < 0 {
				return false
			}
		}
	}
	for _, tag := range []string{"[maximum level]", "[required level]", "[purchase cost]"} {
		groups := sectionCellGroups(cells, tag)
		if len(groups) != 1 || len(groups[0]) == 0 {
			return false
		}
		for _, v := range groups[0] {
			if v.Type != 0 || v.Value <= 0 {
				return false
			}
		}
	}
	if cap, err := awakeningCap(cells, growth, after); err != nil || cap != 0 {
		return false
	}
	branch, ok := p.awakeningBranch(growth, after)
	if !ok {
		return false
	}
	for _, s := range p.Skills {
		if s.ID == id {
			return false
		}
	}
	for _, tag := range []string{"[skill]", "[awakening skill]"} {
		width := 2
		if tag == "[skill]" {
			width = 3
		}
		for _, row := range sectionCellGroups(branch, tag) {
			if len(row)%width != 0 {
				return false
			}
			for j := 0; j < len(row); j += width {
				if row[j].Type != 0 || row[j].Value == int32(id) {
					return false
				}
			}
		}
	}
	// All paid CN transitional passives are learnable without prerequisites
	// by level 115. Reuse the ordinary stage and purchase checks.
	cost, err := p.AwakenedSkillLearningCost(id, 0, 1, 0, 115, growth, before, nil)
	return err == nil && cost > 0
}

func awakeningScalar(cells []pvf.Token, key string, fallback int32) (int32, error) {
	v := section(cells, key)
	if v == nil {
		return fallback, nil
	}
	if len(v) != 1 || v[0].Type != 0 || v[0].Value < 0 {
		return 0, fmt.Errorf("invalid skill field %s", key)
	}
	return v[0].Value, nil
}

// The 18-cell table contains one row per awakening, not cumulative
// capabilities. Some transitional skills disappear in the third stage.
func awakeningCap(cells []pvf.Token, growth, stage byte) (int32, error) {
	if growth >= 6 || stage > 3 {
		return 0, fmt.Errorf("invalid skill branch")
	}
	a := section(cells, "[awakening maximum level]")
	g := section(cells, "[growtype maximum level]")
	if len(g) != 0 && len(g) != 6 || len(a) != 0 && len(a) != 18 {
		return 0, fmt.Errorf("malformed skill cap table")
	}
	var cap int32
	if len(g) > 0 {
		if g[growth].Type != 0 || g[growth].Value < 0 {
			return 0, fmt.Errorf("invalid growth cap")
		}
		cap = g[growth].Value
	}
	if stage > 0 && len(a) > 0 {
		n := a[6*(stage-1)+growth]
		if n.Type != 0 || n.Value < 0 {
			return 0, fmt.Errorf("invalid awakening cap")
		}
		cap = max(cap, n.Value)
	}
	if gates := section(cells, "[skill fitness second growtype]"); len(gates) > 0 {
		first := int32(4)
		for _, t := range gates {
			if t.Type != 0 || t.Value < 0 || t.Value > 3 {
				return 0, fmt.Errorf("invalid awakening gate")
			}
			first = min(first, t.Value)
		}
		if int32(stage) < first {
			return 0, nil
		}
	}
	absolute, err := awakeningScalar(cells, "[maximum level]", 1)
	return min(cap, absolute), err
}

// AwakeningSkills is the cumulative *free* floor to merge into both skill
// pages. The caller keeps higher purchased ranks. The source has a separate
// PvP list, which must not grant skills in the ordinary town.
func (p Profession) AwakeningSkills(growth, stage, level byte, skillmasterBonus ...int) ([]Skill, error) {
	bonus := 0
	if len(skillmasterBonus) > 0 {
		bonus = skillmasterBonus[0]
	}
	if bonus < 0 || bonus > 255 {
		return nil, fmt.Errorf("invalid skillmaster bonus")
	}
	if stage == 0 {
		return nil, nil
	}
	branch, ok := p.awakeningBranch(growth, stage)
	if !ok {
		return nil, fmt.Errorf("unavailable awakening branch")
	}
	grants := map[uint16]Skill{}
	for _, group := range sectionCellGroups(branch, "[awakening skill]") {
		if len(group)%2 != 0 {
			return nil, fmt.Errorf("malformed awakening grants")
		}
		for i := 0; i < len(group); i += 2 {
			id, rank := group[i], group[i+1]
			if id.Type != 0 || rank.Type != 0 || id.Value < 1 || id.Value > 65535 || rank.Value < 1 || rank.Value > 255 {
				return nil, fmt.Errorf("invalid awakening grant")
			}
			key := uint16(id.Value)
			def, ok := p.SkillDefinitions[key]
			if !ok {
				return nil, fmt.Errorf("missing awakening skill %d", key)
			}
			required, err := awakeningScalar(def.Cells, "[required level]", 1)
			if err != nil {
				return nil, err
			}
			if required <= int32(level) && grants[key].Level < byte(rank.Value) {
				grants[key] = Skill{ID: key, Level: byte(rank.Value), Condition: required}
			}
		}
	}
	if id := p.decemberAwakening567(growth, stage, level); id != 0 && grants[id].Level == 0 {
		required, err := awakeningScalar(p.SkillDefinitions[id].Cells, "[required level]", 1)
		if err != nil {
			return nil, err
		}
		grants[id] = Skill{ID: id, Level: 1, Condition: required}
	}
	for key, def := range p.SkillDefinitions {
		// Initial fixed skills (e.g. basic attack) belong to the ordinary
		// preset and must not be introduced by awakening.
		if section(def.Cells, "[fixed level skill]") == nil || len(section(def.Cells, "[awakening maximum level]")) == 0 || section(def.Cells, "[expert skill]") != nil {
			continue
		}
		cap, err := awakeningCap(def.Cells, growth, stage)
		if err != nil {
			return nil, err
		}
		if cap == 0 {
			continue
		}
		required, err := awakeningScalar(def.Cells, "[required level]", 1)
		if err != nil {
			return nil, err
		}
		fixed, err := awakeningFixedRank(def.Cells, int32(level)-required, cap, int32(bonus))
		if err != nil {
			return nil, fmt.Errorf("skill %d: %w", key, err)
		}
		if fixed > grants[key].Level {
			grants[key] = Skill{ID: key, Level: fixed, Condition: required}
		}
	}
	out := make([]Skill, 0, len(grants))
	for _, s := range grants {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Skill) int { return int(a.ID) - int(b.ID) })
	return out, nil
}

func awakeningFixedRank(cells []pvf.Token, delta, cap int32, skillmasterBonus ...int32) (byte, error) {
	start, end := -1, -1
	for i, t := range cells {
		if t.Type != 3 {
			continue
		}
		switch t.Text {
		case "[fixed level skill]":
			if start >= 0 {
				return 0, fmt.Errorf("duplicate fixed skill rule")
			}
			start = i + 1
		case "[/fixed level skill]":
			end = i
		}
	}
	if start < 0 || end < start {
		return 0, fmt.Errorf("incomplete fixed skill rule")
	}
	rule := cells[start:end]
	step, e1 := awakeningScalar(rule, "[interval level]", 0)
	add, e2 := awakeningScalar(rule, "[add level per interval]", 0)
	contract, e3 := awakeningScalar(rule, "[is apply contract skillmaster]", -1)
	if e1 != nil || e2 != nil || e3 != nil || step <= 0 || add <= 0 || contract < 0 || contract > 1 {
		return 0, fmt.Errorf("invalid fixed skill rule")
	}
	// Only explicit source fixed-skill contract rules get the currently active
	// source-backed skillmaster bonus; learned ranks and SP are untouched.
	if contract == 1 && len(skillmasterBonus) > 0 {
		delta += skillmasterBonus[0]
	}
	if delta < 0 {
		return 0, nil
	}
	rank := min(int64(cap), 1+int64(delta/step)*int64(add))
	if rank < 1 || rank > 255 {
		return 0, fmt.Errorf("invalid fixed skill rank")
	}
	return byte(rank), nil
}
