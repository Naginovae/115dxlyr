package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestDreamTower567Actual(t *testing.T) {
	p, d := os.Getenv("DNF_TEST_CONQUEST_CACHE"), os.Getenv("DNF_TEST_DREAM_SOURCE")
	if p == "" || d == "" {
		t.Skip("current source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportDreamTower567(a, d)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Floors) != 10 || r.Level != 115 || r.Fame != 33992 || r.RewardItem != 10401446 {
		t.Fatal("source mismatch")
	}
	for _, f := range r.Floors {
		if len(f.Milestones) != 10 || f.Dungeon.ClearMap == 0 || len(f.Exits) == 0 {
			t.Fatal("unusable floor")
		}
	}
}
