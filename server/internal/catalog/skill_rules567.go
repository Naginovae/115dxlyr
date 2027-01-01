package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The 56.7.15 channel still uses the shared 56.5 starter for creation.
// These are the learning-rule differences in the 683e35e41dda skill export.
// Match by script path because the common skills occur in every profession.
var skillRules567 = map[string]map[string][]int32{
	"common/escapebackstep":  {"[purchase cost]": {0}},
	"swordman/autoguard":     {"[purchase cost]": {50}, "[growtype maximum level]": {0, 1, 0, 0, 0, 0}, "[maximum level]": {11}},
	"gunner/bulletguard":     {"[growtype maximum level]": {0, 1, 0, 0, 0, 0}, "[maximum level]": {11}},
	"gunner/fastshoot":       {"[growtype maximum level]": {1, 1, 1, 1, 1, 1}, "[maximum level]": {11}},
	"priest/scythemastery":   {"[purchase cost]": {20}},
	"priest/hearthings":      {"[purchase cost]": {30}},
	"priest/devilstrike":     {"[growtype maximum level]": {0, 0, 0, 0, 1, 0}, "[maximum level]": {11}},
	"priest/fallingsoul":     {"[purchase cost]": {30}, "[growtype maximum level]": {0, 0, 0, 0, 10, 0}, "[maximum level]": {20}},
	"atgunner/bulletguard":   {"[growtype maximum level]": {0, 1, 0, 0, 0, 0}, "[maximum level]": {11}},
	"atgunner/fastshoot":     {"[growtype maximum level]": {1, 1, 1, 1, 1, 0}, "[maximum level]": {11}},
	"thief/shiningcut":       {"[growtype maximum level]": {60, 60, 0, 60, 60, 60}},
	"atfighter/autoload":     {"[growtype maximum level]": {0, 0, 0, 0, 0, 0}, "[maximum level]": {0}},
	"atmage/paradigmdito":    {"[pre required skill]": {106, 1, 93, 1}},
	"atmage/swarm":           {"[pre required skill]": {101, 1}},
	"atmage/elementalchange": {"[growtype maximum level]": {0, 1, 0, 0, 0, 0}, "[maximum level]": {1}},
	"atmage/crowlingmyst":    {"[pre required skill]": {90, 1}},
	"atmage/dimensionleap":   {"[required level range]": {2}, "[growtype maximum level]": {0, 0, 0, 0, 0, 1}, "[maximum level]": {11}},
	"knight/divineshield":    {"[growtype maximum level]": {0, 0, 0, 1, 0, 0}, "[maximum level]": {11}},
	"knight/natureguardian":  {"[growtype maximum level]": {0, 1, 0, 0, 0, 0}, "[maximum level]": {11}},
	"atpriest/cutindash":     {"[growtype maximum level]": {60, 60, 60, 0, 60, 0}},
}

// WithSkillRules567 never rewrites the shared catalog or its save identity.
func (c Starter) WithSkillRules567() (Starter, error) {
	c.Professions = slices.Clone(c.Professions)
	for i := range c.Professions {
		p := &c.Professions[i]
		p.SkillDefinitions = maps.Clone(p.SkillDefinitions)
		if additions := missingSkillRules567[p.ID]; len(additions) != 0 {
			if p.SkillDefinitions == nil {
				p.SkillDefinitions = make(map[uint16]Script)
			}
			for id, def := range additions {
				if _, exists := p.SkillDefinitions[id]; !exists {
					def.Cells = slices.Clone(def.Cells)
					p.SkillDefinitions[id] = def
				}
			}
		}
		if err := p.addDecemberSkills567(); err != nil {
			return Starter{}, err
		}
		for id, d := range p.SkillDefinitions {
			path := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(d.Path), "skill/"), ".skl")
			// These five casts have a command and cooldown, but only
			// tooltip [type] rows. They appear in the client's SP presets.
			switch path {
			case "priest/mortalgospel", "priest/direstream", "priest/doomcrush",
				"atmage/spiralpress", "atmage/violentstorm":
				if skillDefinitionKind(d) == "" && len(section(d.Cells, "[command]")) != 0 {
					d.Cells = append(slices.Clone(d.Cells), pvf.Token{Type: 3, Text: "[type]"}, pvf.Token{Type: 6, Text: "[active]"})
					p.SkillDefinitions[id] = d
				}
			case "atgunner/nitromotor":
				// Multi-rank passive using the CN default level step.
				if section(d.Cells, "[required level range]") == nil {
					d.Cells = append(slices.Clone(d.Cells), pvf.Token{Type: 3, Text: "[required level range]"}, pvf.Token{Value: 1})
					p.SkillDefinitions[id] = d
				}
			}
			rules := skillRules567[path]
			if rules == nil {
				continue
			}
			d.Cells = slices.Clone(d.Cells)
			for tag, values := range rules {
				row := section(d.Cells, tag)
				if len(row) != len(values) {
					return Starter{}, fmt.Errorf("unexpected 567 skill rule %s %s", path, tag)
				}
				for j, value := range values {
					if row[j].Type != 0 {
						return Starter{}, fmt.Errorf("non-numeric 567 skill rule %s %s", path, tag)
					}
					row[j].Value = value
				}
			}
			p.SkillDefinitions[id] = d
		}
	}
	return c, nil
}
