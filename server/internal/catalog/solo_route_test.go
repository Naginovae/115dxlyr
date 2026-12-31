package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestSoloRouteCatalog(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	l, e := ImportLegionSolo(a)
	if e != nil {
		t.Error(e)
	}
	for k, v := range l {
		t.Log(k, v.Name, v.Order(time.Now()), v.Reward, len(v.Missions))
	}
	for _, id := range []byte{13, 14, 15} {
		var d []Dungeon
		if id == 13 {
			d, e = ImportInaeRoute(a)
		} else {
			d, e = ImportSoloRaidTail(a, id, 1)
		}
		if e != nil || len(d) == 0 {
			t.Errorf("raid %d %v", id, e)
		} else {
			if id == 14 && (len(d) != 12 || d[0].ID != 100004616 || d[1].ID != 100004617 || d[11].ID != 100004604) {
				t.Error("unexpected Diregie phase order")
			}
			if id == 15 && (len(d) != 19 || d[13].ID != 100005153 || d[13].Rooms[0].ID != 100017689 || d[13].Rooms[0].Monsters[0].Template != 109019671 || d[18].ID != 100005156) {
				t.Error("unexpected Michaela phase order")
			}
			t.Log("raid", id, len(d), d[len(d)-1].ID)
		}
	}
}
