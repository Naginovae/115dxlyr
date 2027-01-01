package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestUtilityActual567(t *testing.T) {
	path := os.Getenv("DNF_TEST_UTILITY_CACHE")
	if path == "" {
		t.Skip("current utility cache required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	tok, e := a.Tokens(KnightShieldsPath567)
	if e != nil {
		t.Fatal(e)
	}
	shield, e := ParseKnightShields567(tok)
	if e != nil {
		t.Fatal(e)
	}
	if len(shield) != 25 {
		t.Fatalf("shield count %d", len(shield))
	}
	if !shield[113370003].Allows(12, 1, 1, nil) || shield[113370003].Allows(12, 2, 115, nil) || shield[113370007].Allows(12, 1, 115, nil) || !shield[113370007].Allows(12, 1, 115, func(q uint32) bool { return q == 12735 }) {
		t.Fatal("shield gate")
	}
	s, e := LoadSkyExploration567(a)
	if e != nil {
		t.Fatal(e)
	}
	if s.Fame != 58950 || s.ReduceSeconds != 120 || s.Accelerate != (SkyCost567{10401346, 1}) || len(s.Routes) != 3 {
		t.Fatalf("sky source %#v", s)
	}
	want := []SkyRoute567{{0, 14400, SkyCost567{10401346, 120}, SkyCost567{10422826, 1}, 0, 10422829}, {1, 43200, SkyCost567{10401346, 360}, SkyCost567{10422827, 1}, 0, 10422830}, {2, 72000, SkyCost567{10401346, 600}, SkyCost567{10422828, 1}, 1, 10422831}}
	for _, r := range want {
		if s.Routes[r.Index] != r {
			t.Fatalf("route %d differs", r.Index)
		}
	}
	if remain, e := s.Remaining(0, 1000, 1060, 2); e != nil || remain != 14100 {
		t.Fatalf("remaining %d %v", remain, e)
	}
	if remain, e := s.Remaining(0, 1000, 15400, 0); e != nil || remain != 0 {
		t.Fatal("complete")
	}
}
