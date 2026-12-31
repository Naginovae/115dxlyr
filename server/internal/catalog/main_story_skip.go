package catalog

import (
	"maps"
	"slices"
)

type storyStep struct {
	id         uint32
	groups     [][]uint32
	collisions []uint32
	question   uint32
	answer     int32
	targeted   bool
}

// MainStoryAvailable returns the current epic frontier without completing
// anything. The same job and branch checks are used when skipping a chain.
func MainStoryAvailable(qc *QuestCatalog, level byte, job string, growth byte, states map[uint32]string) []uint32 {
	return planStory(qc, level, job, growth, states, false)
}

// MainStorySkipPlan contains each newly reachable epic exactly once, in
// prerequisite order. Normal quest settlement is intentionally separate.
func MainStorySkipPlan(qc *QuestCatalog, level byte, job string, growth byte, states map[uint32]string) []uint16 {
	ids := planStory(qc, level, job, growth, states, true)
	out := make([]uint16, len(ids))
	for i, id := range ids {
		out[i] = uint16(id)
	}
	return out
}

func storyCandidate(qc *QuestCatalog, d QuestDefinition, level byte, job string, growth byte, states map[uint32]string, skip bool) (storyStep, bool) {
	step := storyStep{id: d.ID, groups: d.PrerequisiteGroups, collisions: d.CollisionQuests}
	if d.Grade != "[epic]" || len(d.Pending) > 0 || d.JobChangeQuest != 0 || d.IsEvent || d.HasCreatureRequirement || d.HasExpertRequirement || d.ExposedByNPC == 0 ||
		uint32(level) < d.MinimumLevel || uint32(level) > d.MaximumLevel || skip && firstQuestInt(d.Script.Cells, "[isNotClear LevelUp System]", 0) != 0 {
		return step, false
	}
	if len(d.Jobs) > 0 && !slices.Contains(d.Jobs, "[all]") && !slices.Contains(d.Jobs, job) {
		return step, false
	}
	for _, grow := range d.GrowTypes {
		if grow != -1 && grow != int32(growth) {
			return step, false
		}
	}
	// [target character] entries are job/growth/awakening triples. In the
	// CN data, Bakal 21008 explicitly lists Knight 0..3 and its alternative
	// 21020 has [grow type] 4. The stored branch index needs no +1 here.
	targets := sectionCellGroups(d.Script.Cells, "[target character]")
	if len(targets) > 0 {
		for _, block := range targets {
			if len(block) == 0 || len(block)%3 != 0 {
				return step, false
			}
			for j := 0; j < len(block); j += 3 {
				cl, grow, awakening := block[j], block[j+1], block[j+2]
				if cl.Type != 6 || grow.Type != 0 || awakening.Type != 0 {
					return step, false
				}
				if (cl.Text == job || cl.Text == "[all]") && (grow.Value == -1 || grow.Value == int32(growth)) && (awakening.Value == -1 || awakening.Value == 0) {
					step.targeted = true
				}
			}
		}
		if !step.targeted {
			return step, false
		}
	}
	for _, v := range section(d.Script.Cells, "[collision accept quest]") {
		if v.Type != 0 || v.Value <= 0 || states[uint32(v.Value)] == "accepted" {
			return step, false
		}
	}
	if len(step.groups) == 0 && len(d.Prerequisites) > 0 {
		step.groups = [][]uint32{d.Prerequisites}
	}
	for _, group := range sectionCellGroups(d.Script.Cells, "[pre required quest]") {
		if len(group) == 0 || len(step.groups) == 0 {
			return step, false
		}
	}
	if a := sectionCellGroups(d.Script.Cells, "[pre required quest answer]"); len(a) > 0 {
		if len(a) != 1 || len(a[0]) != 2 || a[0][0].Type != 0 || a[0][1].Type != 0 || a[0][0].Value <= 0 || a[0][1].Value < 0 {
			return step, false
		}
		step.question, step.answer = uint32(a[0][0].Value), a[0][1].Value
		parent, ok := qc.Quests[step.question]
		if !ok || parent.Grade != "[epic]" || parent.Kind != "[question]" {
			return step, false
		}
	}
	return step, true
}

func (step storyStep) ready(states map[uint32]string, answers map[uint32]int32) bool {
	if step.question != 0 && (states[step.question] != "completed" || answers[step.question] != step.answer) {
		return false
	}
	for _, id := range step.collisions {
		if id != step.id && (states[id] == "completed" || states[id] == "accepted") {
			return false
		}
	}
	if len(step.groups) == 0 {
		return true
	}
	// A section is a conjunction. Repeated sections are alternatives.
	for _, group := range step.groups {
		ok := len(group) > 0
		for _, id := range group {
			if id == 0 || states[id] != "completed" {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func planStory(qc *QuestCatalog, level byte, job string, growth byte, saved map[uint32]string, skip bool) []uint32 {
	if qc == nil || job == "" || level < 2 {
		return nil
	}
	states := maps.Clone(saved)
	if states == nil {
		states = make(map[uint32]string)
	}
	steps := make([]storyStep, 0)
	var out []uint32
	// An accepted/completed answer takes priority. With no saved choice,
	// the skip uses only an explicitly scripted answer numbered zero.
	answers := map[uint32]int32{}
	for id, d := range qc.Quests {
		if id == 0 || id >= 40000 || d.ID != id || d.Grade != "[epic]" || d.JobChangeQuest != 0 {
			continue
		}
		if states[id] == "accepted" && !skip {
			out = append(out, id)
		}
		step, ok := storyCandidate(qc, d, level, job, growth, states, skip)
		if !ok {
			continue
		}
		if step.question != 0 && (states[id] == "accepted" || states[id] == "completed") {
			if old, ok := answers[step.question]; ok && old != step.answer {
				answers[step.question] = -1
			} else {
				answers[step.question] = step.answer
			}
		}
		if states[id] == "completed" || (!skip && states[id] == "accepted") {
			continue
		}
		steps = append(steps, step)
	}
	// A targeted quest wins over its generic collision peer, e.g. Zelva
	// 3869 for a female Slayer and 23134 for an Imperial Knight.
	slices.SortFunc(steps, func(a, b storyStep) int {
		if a.targeted != b.targeted {
			if a.targeted {
				return -1
			}
			return 1
		}
		return int(a.id) - int(b.id)
	})
	for len(steps) > 0 {
		ready := make([]storyStep, 0, 1)
		pending := steps[:0]
		for _, step := range steps {
			if step.ready(states, answers) {
				ready = append(ready, step)
			} else {
				pending = append(pending, step)
			}
		}
		if len(ready) == 0 {
			break
		}
		for _, step := range ready {
			// The previous member of the same wave may have blocked this one.
			if step.ready(states, answers) {
				out = append(out, step.id)
				states[step.id] = "completed"
			}
		}
		if !skip {
			break
		}
		steps = pending
	}
	return out
}
