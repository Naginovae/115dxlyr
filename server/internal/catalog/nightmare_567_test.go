package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestNightmare567RealSourceAndPenalty(t *testing.T) {
	for ms, want := range map[int64]int32{0: 0, 9: 0, 10: -1, 1000: -100, 7780: -778, 3600000: -360000, 7200000: -360000} {
		if got := NightmareTimePenalty(ms, -1); got != want {
			t.Fatal(ms, got, want)
		}
	}
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("requires actual source")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := ImportConquest(a)
	if e != nil {
		t.Fatal(e)
	}
	if e = ValidateNightmare567(a, rules[32]); e != nil {
		t.Fatal(e)
	}
}
