package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingNativeSkillRules567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip("current starter fixture required")
	}
	old, err := LoadStarter(filepath.Join(dir, "starter.json"), "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7")
	if err != nil {
		t.Fatal(err)
	}
	now, err := old.WithSkillRules567()
	if err != nil {
		t.Fatal(err)
	}
	oldN, newN := 0, 0
	for i, p := range now.Professions {
		oldN += len(old.Professions[i].SkillDefinitions)
		newN += len(p.SkillDefinitions)
	}
	if oldN != 3321 || newN != 3336 {
		t.Fatalf("skill index %d -> %d", oldN, newN)
	}
	p, err := now.Profession(3)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		level, growth, stage, rank byte
		pre                        map[uint16]byte
		valid                      bool
	}{
		{100, 3, 3, 1, map[uint16]byte{397: 1}, true},
		{115, 3, 3, 1, map[uint16]byte{397: 1}, true},
		{99, 3, 3, 1, map[uint16]byte{397: 1}, false},
		{115, 3, 2, 1, map[uint16]byte{397: 1}, false},
		{115, 3, 3, 2, map[uint16]byte{397: 1}, false},
		{115, 2, 3, 1, map[uint16]byte{397: 1}, false},
		{115, 3, 3, 1, nil, false},
	} {
		cost, e := p.AwakenedSkillLearningCost(422, 0, x.rank, 0, x.level, x.growth, x.stage, x.pre)
		if (e == nil) != x.valid || cost != 0 {
			t.Fatalf("%+v cost=%d err=%v", x, cost, e)
		}
	}
}
