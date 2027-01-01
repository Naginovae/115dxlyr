package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Extracted from all 18 actual 56.7.15 profession indexes, 3336 skills.
// Original C# PvfGameContent maps kind5 raw 1/11/25/39/55/71/89/125
// to 0/1/2/3/4/5/6/8. Current kind7 198475059 is held-direction,
// 3915481 is a separator (cross-checked against migrated original commands).
// One conflicting double command (job14 skill30) deliberately omitted as in old projector.
//
//go:embed skill_command_defaults567.json
var nativeSkillCommands567 []byte

func (c Starter) WithSkillCommandDefaults567() (Starter, error) {
	var source struct {
		Source   string                     `json:"source"`
		Defaults map[byte]map[uint16][]byte `json:"defaults"`
	}
	if err := json.Unmarshal(nativeSkillCommands567, &source); err != nil {
		return Starter{}, err
	}
	if source.Source != "c2da8fa402148e40c5038da15f68cece68fcf57e220528c74d84d772b20cb3b6" || len(source.Defaults) != 18 {
		return Starter{}, fmt.Errorf("skill command defaults source mismatch")
	}
	c.Professions = slices.Clone(c.Professions)
	for i := range c.Professions {
		p := &c.Professions[i]
		row := source.Defaults[p.ID]
		for id, seq := range row {
			if _, ok := p.SkillDefinitions[id]; !ok || len(seq) == 0 || len(seq) > 32 {
				return Starter{}, fmt.Errorf("invalid source command for %d/%d", p.ID, id)
			}
			for _, token := range seq {
				if token > 12 {
					return Starter{}, fmt.Errorf("invalid source command token")
				}
			}
		}
		p.skillCommandDefaults567 = row
	}
	return c, nil
}

// SkillCommandsWithDefaults follows the legacy C# full N19 snapshot:
// absent overrides get the genuine script defaults; explicit empty slices
// stay empty. We never persist these defaults as character overrides.
func (p Profession) SkillCommandsWithDefaults(overrides map[uint16][]byte) map[uint16][]byte {
	if p.skillCommandDefaults567 == nil {
		return overrides
	}
	commands := maps.Clone(p.skillCommandDefaults567)
	for id, keys := range overrides {
		commands[id] = keys
	}
	return commands
}
