package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestArbitrator567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("actual cache needed")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportArbitrator567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Stones) != 40 || len(r.Passes) != 26 || len(r.Rewards) != 206 {
		t.Fatalf("wrong source counts %d/%d/%d", len(r.Stones), len(r.Passes), len(r.Rewards))
	}
	for _, m := range r.Mazes {
		if len(m.Rooms) != 2 || len(m.Rooms[1].Monsters) != 22 || m.Rooms[1].Monsters[21].Template != 109016039 || m.Rooms[1].Monsters[21].HellOrder != 2 {
			t.Fatalf("bad wave in %d", m.ClearMap)
		}
	}
}
