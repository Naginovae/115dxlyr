package catalog

import (
	"slices"
	"strings"
)

// Verified source paths from the original 56.7.15 PVF; only this early
// scenario is adjusted. No quest is accepted, completed or skipped here.
func EarlyStory567(d QuestDefinition) bool {
	return d.Grade == "[epic]" && d.JobChangeQuest == 0 && d.MinimumLevel <= 22 && (strings.HasPrefix(d.Script.Path, "contents/2022/new_scenario_renewal/season_1/grandflores/quest/") || strings.HasPrefix(d.Script.Path, "contents/2022/new_scenario_renewal/season_1/skycastle/quest/"))
}

// Previous must have actually completed and be a prerequisite of the only
// eligible direct successor. A relation list, if present, takes precedence.
// Mirrors the enabled prior C# StoryExperienceHandoff rule for this scope.
func EarlyStoryHandoff567(qc *QuestCatalog, previous uint32, level byte, job string, growth byte, states map[uint32]string) (uint32, byte, bool) {
	if qc == nil || states[previous] != "completed" || !EarlyStory567(qc.Quests[previous]) {
		return 0, 0, false
	}
	p := qc.Quests[previous]
	relations := section(p.Script.Cells, "[relation quest]")
	var target uint32
	var required byte
	for id, d := range qc.Quests {
		if id == previous || !EarlyStory567(d) || states[id] == "accepted" || states[id] == "completed" || d.MinimumLevel < 1 || d.MinimumLevel > 22 {
			continue
		}
		if len(relations) > 0 {
			matched := false
			for _, r := range relations {
				if r.Type == 0 && r.Value > 0 && uint32(r.Value) == id {
					matched = true
				}
			}
			if !matched {
				continue
			}
		}
		groups := d.PrerequisiteGroups
		if len(groups) == 0 && len(d.Prerequisites) > 0 {
			groups = [][]uint32{d.Prerequisites}
		}
		follows := false
		for _, group := range groups {
			complete := len(group) > 0
			for _, q := range group {
				if states[q] != "completed" {
					complete = false
					break
				}
			}
			if complete && slices.Contains(group, previous) {
				follows = true
				break
			}
		}
		if !follows {
			continue
		}
		lv := max(level, byte(d.MinimumLevel))
		c, ok := storyCandidate(qc, d, lv, job, growth, states, false)
		if !ok || !c.ready(states, nil) {
			continue
		}
		if target != 0 {
			return 0, 0, false
		}
		target, required = id, byte(d.MinimumLevel)
	}
	return target, required, target != 0
}

// Actual map 38/3 contains the 39/0 portal row followed by an explicit
// quest condition 3156. A source change must not silently reuse this gate.
func EarlyStoryGate567(area WorldArea) bool {
	if area.Town != 38 || area.Area != 3 || area.MapPath != "map/cataclysm/town/elvengard/elvengard_hendon_storm.map" {
		return false
	}
	c := area.Map.Cells
	for i, t := range c {
		if t.Type != 3 || t.Text != "[quest condition]" || i < 6 || i+2 >= len(c) {
			continue
		}
		if c[i+1].Type == 0 && c[i+1].Value == 3156 && c[i+2].Text == "[/quest condition]" && c[i-2].Type == 0 && c[i-2].Value == 39 && c[i-1].Type == 0 && c[i-1].Value == 0 {
			return true
		}
	}
	return false
}
