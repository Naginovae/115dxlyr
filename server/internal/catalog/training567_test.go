package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestTraining567RealSource(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("requires exact source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	ds, e := ImportTraining567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(ds) != 7 {
		t.Fatal(len(ds))
	}
	for id, want := range map[uint32]uint32{5000: 36250, 7142: 76032, 100003314: 100008784, 100003651: 100010443, 100003652: 100010443, 100003653: 100010443, 100003654: 100010443} {
		d := ds[id]
		var start uint32
		for _, r := range d.Rooms {
			if [2]byte{r.X, r.Y} == d.Start {
				start = r.ID
			}
			if len(r.Monsters) != 0 || len(r.AICharacters) != 0 {
				t.Fatal(id, "actor")
			}
		}
		if start != want || !d.NoFatigue || !d.NoExperience {
			t.Fatal(id, start, d)
		}
	}
}
