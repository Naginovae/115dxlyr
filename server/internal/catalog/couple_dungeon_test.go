package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestCoupleDungeonActualSource(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	d, e := ImportCoupleDungeon(a)
	if e != nil {
		t.Fatal(e)
	}
	if d.ID != 3541 || d.ClearMap != 25294 || len(d.Rooms) != 1 || len(d.Rooms[0].Monsters) != 3 || !d.NoExperience || !d.NoFatigue || d.Difficulty != 2 {
		t.Fatal("wrong imported dungeon")
	}
	t.Logf("actual source 3541 -> room %d, monsters %v, no fatigue/experience/clear reward", d.ClearMap, d.Rooms[0].Monsters)
}
