package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestRaidRoutesCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	routes, err := ImportRaidRoutes(a)
	if err != nil {
		t.Error(err)
	}
	for _, spec := range []struct {
		id          byte
		level, fame uint32
		count       int
		first, last uint32
	}{
		{2, 95, 6436, 26, 291100340, 291100339},
		{3, 95, 6436, 15, 4988, 5003},
		{6, 100, 9885, 9, 100000236, 100000271},
		{7, 100, 12068, 18, 100000607, 100000612},
		{8, 110, 18774, 16, 100003153, 100003149},
		{11, 110, 30135, 17, 100003660, 100003667},
		{12, 115, 47684, 10, 100004112, 100004102},
	} {
		route := routes[spec.id]
		if len(route) != spec.count || route[0].ID != spec.first || route[len(route)-1].ID != spec.last {
			t.Errorf("raid %d incorrect route (%d stages)", spec.id, len(route))
			continue
		}
		var ids []uint32
		actors := make(map[uint32]bool)
		for _, d := range route {
			ids = append(ids, d.ID)
			if len(d.Rooms) != 1 || d.Start != d.Boss || d.MinimumLevel < spec.level || d.MinimumFame != spec.fame || !d.NoFatigue || !d.NoExperience || !d.ExcludeGoldDrop {
				t.Fatalf("invalid raid stage %d", d.ID)
			}
			r := d.Rooms[0]
			if [2]byte{r.X, r.Y} != d.Start || r.ID == 0 || len(r.Monsters) == 0 {
				t.Fatalf("invalid room %d", r.ID)
			}
			for i, m := range r.Monsters {
				actors[m.Template] = true
				if m.Rank != 3 || m.Template == 0 || m.Level == 0 || m.Team != 100 || m.Row != uint32(i) || m.Template == 109011200 {
					t.Fatalf("invalid raid boss %+v", m)
				}
			}
			if d.ID == 291100349 && len(r.Monsters) != 2 || d.ID == 100004110 && len(r.Monsters) != 3 {
				t.Errorf("missing partner boss in %d", d.ID)
			}
		}
		if spec.id == 2 && len(actors) < 16 || spec.id == 6 && !actors[109011129] || spec.id == 11 && !actors[109016295] {
			t.Errorf("incomplete raid %d actors: %v", spec.id, actors)
		}
		if spec.id == 11 && (!actors[109016290] || !actors[109016291] || !actors[109016297] || !actors[109016490] || !actors[109016274]) {
			t.Error("missing Sun/Moon, Terminus or Mu actors")
		}
		if spec.id == 12 && (route[9].Rooms[0].ID != 100012634 || !actors[109017232]) {
			t.Error("unexpected Nabel phase-one map or actor")
		}
		t.Logf("raid %d fame %d stages %d order %d", spec.id, route[0].MinimumFame, len(ids), ids)
	}
}
