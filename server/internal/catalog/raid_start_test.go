package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestRaidStartsFromCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	stages, err := ImportDiregieStages(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range DiregieStageOrder() {
		d := stages[id]
		if d.ID != id || d.MinimumLevel != 115 || d.MinimumFame != 60153 || !d.NoFatigue || !d.NoExperience || !d.ExcludeGoldDrop || len(d.Rooms) != 1 {
			t.Fatalf("invalid Diregie stage %d", id)
		}
		r := d.Rooms[0]
		if r.ID != 100015228+(id-100004610) || len(r.Monsters) != 1 || r.Monsters[0].Template != 109018549+(id-100004610) || r.Monsters[0].Level != 145 || r.Monsters[0].Rank != 3 {
			t.Fatalf("unexpected stage %d map or actors %d %v", id, r.ID, r.Monsters)
		}
	}
	d, err := ImportInaeStart(a)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != 100004498 || d.MinimumLevel != 115 || d.MinimumFame != 72688 || !d.NoFatigue || !d.NoExperience || !d.ExcludeGoldDrop || d.Start != [2]byte{3, 0} || len(d.Rooms) != 3 {
		t.Fatal("invalid Inae starting area")
	}
	for i, tc := range []struct{ id, monster uint32 }{{100014769, 109018345}, {100014780, 109018341}, {100014783, 109018344}} {
		r := d.Rooms[i]
		if r.ID != tc.id || [2]byte{r.X, r.Y} != InaeStageOrder()[i] || len(r.Monsters) != 1 || r.Monsters[0].Template != tc.monster || r.Monsters[0].Level != 145 {
			t.Fatalf("unexpected Inae location %d, map %d actors %v", i+1, r.ID, r.Monsters)
		}
	}
}
