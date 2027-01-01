package quest

import (
	"dnflocal/internal/catalog"
	"strings"
)

// Exact current 56.7.15 practice objective, not an arbitrary custom quest.
func expertEnchantPractice567(d catalog.QuestDefinition) bool {
	if d.ID != 11009 || d.Kind != "[custom quest]" || d.JobChangeQuest != 20 || !strings.EqualFold(d.Script.Path, "n_quest/expertjob/normal_60_expert_job_enchanter_5.qst") || len(d.Pending) != 0 || len(d.ObjectiveCells) != 3 || len(d.Prerequisites) != 1 || d.Prerequisites[0] != 11019 {
		return false
	}
	for i, w := range []int32{1, 0, 1} {
		if d.ObjectiveCells[i].Type != 0 || d.ObjectiveCells[i].Value != w {
			return false
		}
	}
	sub := cells(d.Script.Cells, "[sub type]")
	return len(sub) == 1 && sub[0].Type == 0 && sub[0].Value == 1
}

func expertDisjointPractice567(d catalog.QuestDefinition) bool {
	if d.ID != 10021 || d.Kind != "[self disjoint item]" || d.JobChangeQuest != 20 || !strings.EqualFold(d.Script.Path, "n_quest/expertjob/normal_60_expert_job_disjointer_4.qst") || len(d.Pending) != 0 || len(d.ObjectiveCells) != 3 || len(d.Prerequisites) != 1 || d.Prerequisites[0] != 10020 {
		return false
	}
	for i, w := range []int32{-2, -1, -1} {
		if d.ObjectiveCells[i].Type != 0 || d.ObjectiveCells[i].Value != w {
			return false
		}
	}
	sub := cells(d.Script.Cells, "[sub type]")
	return len(sub) == 1 && sub[0].Type == 0 && sub[0].Value == 0
}
func (s *Session) expertPractice567(d catalog.QuestDefinition) bool {
	return s.ExpertEnchant567 && expertEnchantPractice567(d) || s.ExpertDisjoint567 && expertDisjointPractice567(d)
}
