package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestProficiency567ThresholdAndCap(t *testing.T) {
	p := Proficiency567{Requirements: []uint64{100, 120, 150}, MaxLevelExperience: 42}
	start := ProficiencyState567{Level: 1, Experience: 10}
	state, err := p.Apply(start, 265)
	if err != nil || state != (ProficiencyState567{3, 5}) {
		t.Fatalf("multi-level progression %+v %v", state, err)
	}
	state, err = p.Apply(state, 500)
	if err != nil || state != (ProficiencyState567{3, 42}) {
		t.Fatalf("max cap %+v %v", state, err)
	}
	for _, bad := range []ProficiencyState567{{4, 0}, {3, 43}, {2, 150}} {
		if _, err = p.Apply(bad, 1); err == nil {
			t.Fatal("invalid saved proficiency accepted")
		}
	}
}

func TestProficiency567CurrentPVF(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p, err := ImportProficiency567(a)
	if err != nil {
		t.Fatal(err)
	}
	if p.MaxLevel() != 305 || p.MaxLevelExperience != 589999999 || p.Requirements[0] != 1000000 || p.Requirements[1] != 1040000 || p.Requirements[304] != 150644626479 {
		t.Fatalf("unexpected authored proficiency profile %+v", p.MaxLevel())
	}
	raw, err := a.Tokens("list/stackable.lst")
	if err != nil {
		t.Fatal(err)
	}
	paths, err := IndexedPaths(raw)
	if err != nil {
		t.Fatal(err)
	}
	known := map[uint32]uint64{10316681: 10000000, 10327268: 50000000, 10327269: 50000000, 10327270: 50000000, 10327271: 50000000, 10327272: 50000000, 10332975: 10000000}
	for id, xp := range known {
		s, err := ReadScript(a, paths[id])
		if err != nil {
			t.Fatal(err)
		}
		rule, ok := ParseProficiencyCapsule567(Item{ID: id, Kind: "[etc]", Stackable: true, Source: s})
		if !ok || rule.Experience != xp {
			t.Fatalf("capsule %d malformed", id)
		}
		if rule.AllowsLevel(115) != (id != 10316681) {
			t.Fatalf("capsule level limit %d", id)
		}
	}
	state := ProficiencyState567{Level: 304, Experience: p.Requirements[304] - 1}
	state, err = p.Apply(state, 600000001)
	if err != nil || state.Level != 305 || state.Experience != 589999999 {
		t.Fatalf("actual table final cap %+v %v", state, err)
	}
	t.Logf("%d sourced levels, %d capsule definitions, maximum exp %d", p.MaxLevel(), len(known), p.MaxLevelExperience)
}
