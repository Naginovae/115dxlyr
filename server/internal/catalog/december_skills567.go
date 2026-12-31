package catalog

import (
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

// 56.7.15: the 15 additions to the 18 profession indexes, checked against
// the December .skl learning fields and .chr free-grant lists. The client
// owns the animations, linked-skill effects and in-combat modifiers.
type decemberSkill567 struct {
	id                                 uint16
	path                               string
	active                             bool
	required, interval, maxRank, class int32
	growth                             []byte
	stage                              byte
	prereq, sp                         int32
}

var decemberSkills567 = map[byte][]decemberSkill567{
	0: {
		{353, "swordman/waveawakening", true, 50, 5, 50, 3, []byte{4}, 1, 88, 0},
		{354, "swordman/overkillfinale", true, 50, 5, 50, 2, []byte{3}, 1, 85, 0},
	},
	2: {{406, "gunner/removemodule", false, 40, 2, 1, 1, []byte{3}, 0, 0, 0}},
	3: {
		{421, "mage/trick", false, 30, 2, 11, 5, []byte{5}, 0, 0, 0},
		{422, "mage/esperar", false, 100, 0, 1, 3, []byte{3}, 3, 397, 0},
		{423, "mage/blink", true, 15, 3, 20, 2, []byte{0, 1, 2, 4, 5}, 0, 3, 0},
		{424, "mage/chaserquantize", false, 20, 3, 1, 2, []byte{3}, 0, 0, 0},
	},
	4: {
		{305, "priest/baptismofholyspirit", false, 30, 2, 11, 1, []byte{1}, 0, 0, 0},
		{306, "priest/stifledhatred", true, 50, 3, 1, 2, []byte{4}, 1, 0, 0},
	},
	5: {{445, "atgunner/analysisassist", false, 30, 2, 11, 5, []byte{5}, 0, 0, 0}},
	6: {{279, "thief/ashes", true, 10, 2, 1, 2, []byte{2}, 0, 0, 15}},
	14: {
		{25, "atpriest/graceofholyspirit", false, 30, 0, 11, 0, []byte{1}, 0, 0, 0},
		{320, "atpriest/releasebeads", false, 1, 3, 1, 0, []byte{0, 1, 2, 4, 5}, 0, 0, 0},
		{321, "atpriest/sweetwhisper", true, 50, 3, 1, 3, []byte{4}, 1, 0, 0},
	},
	16: {{349, "archer/fanletter", false, 30, 2, 11, 1, []byte{1}, 0, 0, 0}},
}

func (s decemberSkill567) definition() Script {
	kind := "[passive]"
	if s.active {
		kind = "[active]"
	}
	d := Script{Path: "skill/" + s.path + ".skl", Cells: []pvf.Token{
		{Type: 3, Text: "[type]"}, {Type: 6, Text: kind},
	}}
	add := func(tag string, nums ...int32) {
		d.Cells = append(d.Cells, pvf.Token{Type: 3, Text: tag})
		for _, v := range nums {
			d.Cells = append(d.Cells, pvf.Token{Value: v})
		}
	}
	add("[purchase cost]", s.sp)
	add("[required level]", s.required)
	if s.interval > 0 {
		add("[required level range]", s.interval)
	}
	add("[maximum level]", s.maxRank)
	add("[skill class]", s.class)
	if s.prereq != 0 {
		add("[pre required skill]", s.prereq, 1)
	}
	// Each addition has one learnable rank, even where equipment can
	// increase the displayed level beyond mastery.
	var growth [6]int32
	var caps [18]int32
	var fitness []int32
	for _, g := range s.growth {
		if s.stage == 0 || s.path == "mage/esperar" {
			growth[g] = 1
		}
		if s.stage != 0 {
			for stage := s.stage; stage <= 3; stage++ {
				caps[6*(stage-1)+g] = 1
			}
		}
		fitness = append(fitness, int32(g))
	}
	add("[growtype maximum level]", growth[:]...)
	if s.stage != 0 {
		add("[awakening maximum level]", caps[:]...)
		add("[skill fitness second growtype]", int32(s.stage))
	}
	if s.stage == 0 || s.path == "mage/esperar" || s.path == "priest/stifledhatred" {
		add("[skill fitness growtype]", fitness...)
	}
	return d
}

// Keep the character grant and the minimum level for buying a rank
// separate. Ashes replaces Shining Cut in the creation preset at level 1.
var decemberPreset567 = map[byte]struct {
	growth         byte
	skill, replace uint16
	level          int32
}{
	3: {5, 421, 0, 30}, 4: {1, 305, 0, 30}, 5: {5, 445, 0, 30}, 6: {2, 279, 3, 1},
	14: {1, 25, 0, 30}, 16: {1, 349, 0, 30},
}

// Level-up can unlock a branch passive before the first awakening.
func CrossedDecemberGrant567(job, growth, before, after byte) bool {
	g, ok := decemberPreset567[job]
	return ok && growth == g.growth && int32(before) < g.level && g.level <= int32(after)
}

func (p *Profession) addDecemberSkills567() error {
	p.skillRules567 = true
	for _, s := range decemberSkills567[p.ID] {
		if p.SkillDefinitions == nil {
			p.SkillDefinitions = make(map[uint16]Script)
		}
		if d, exists := p.SkillDefinitions[s.id]; exists {
			if !strings.EqualFold(d.Path, "skill/"+s.path+".skl") {
				return fmt.Errorf("unexpected 56.7 skill %d/%d: %s", p.ID, s.id, d.Path)
			}
			continue
		}
		p.SkillDefinitions[s.id] = s.definition()
	}
	row, ok := decemberPreset567[p.ID]
	if !ok {
		return nil
	}
	p.Branches = slices.Clone(p.Branches)
	for i := range p.Branches {
		b := &p.Branches[i]
		if b.Index != row.growth {
			continue
		}
		b.Skills = slices.Clone(b.Skills)
		grant := Skill{ID: row.skill, Level: 1, Condition: row.level}
		for k, v := range b.Skills {
			if v.ID == row.skill || row.replace != 0 && v.ID == row.replace {
				b.Skills[k] = grant
				return nil
			}
		}
		b.Skills = append(b.Skills, grant)
	}
	return nil
}

// Only these three entries are new [awakening skill] grants. Others,
// including the zero-SP skills 306 and 321, still need player selection.
func (p Profession) decemberAwakening567(growth, stage, level byte) uint16 {
	if !p.skillRules567 {
		return 0
	}
	switch {
	case p.ID == 0 && stage >= 1 && level >= 50 && growth == 3:
		return 354
	case p.ID == 0 && stage >= 1 && level >= 50 && growth == 4:
		return 353
	case p.ID == 3 && stage == 3 && growth == 3 && level >= 100:
		return 422
	}
	return 0
}
