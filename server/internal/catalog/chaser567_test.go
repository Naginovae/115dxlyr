package catalog

import "testing"

func TestChaserQuantize567(t *testing.T) {
	original := Starter{Professions: []Profession{
		{ID: 3, Job: "[mage]", SkillDefinitions: map[uint16]Script{}},
		{ID: 0, Job: "[swordman]"},
	}}
	next, err := original.WithSkillRules567()
	if err != nil {
		t.Fatal(err)
	}
	_, leaked := next.Professions[1].SkillDefinitions[424]
	if len(original.Professions[0].SkillDefinitions) != 0 || len(original.Professions[1].SkillDefinitions) != 0 || leaked {
		t.Fatal("new skill leaked into the old catalog or another class")
	}
	p := next.Professions[0]
	for _, tc := range []struct {
		level, growth, rank byte
		allowed             bool
	}{{19, 3, 1, false}, {20, 3, 1, true}, {115, 3, 1, true}, {115, 3, 2, false}, {115, 0, 1, false}, {115, 2, 1, false}, {115, 4, 1, false}} {
		cost, err := p.SkillLearningCost(424, 0, tc.rank, 0, tc.level, tc.growth, nil)
		if (err == nil) != tc.allowed || cost != 0 {
			t.Fatalf("%+v: cost=%d error=%v", tc, cost, err)
		}
	}
}
