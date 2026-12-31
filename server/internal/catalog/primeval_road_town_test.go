package catalog

import (
	"os"
	"strings"
	"testing"

	"dnflocal/internal/pvf"
)

func TestPrimevalRoadTown(t *testing.T) {
	name := os.Getenv("DNF_TEST_565_CACHE")
	if name == "" {
		t.Skip("set DNF_TEST_565_CACHE for the 56.5.15 event cache")
	}
	a, err := pvf.OpenInspectionCache(name)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	base := pvf.ArchiveSnapshot{Checksum: strings.Repeat("b", 64)}
	w := WorldCatalog{Source: base, Areas: map[string]WorldArea{"38/1": {Town: 38, Area: 1, SeriaReturnWarp: true}}}
	q := QuestCatalog{Source: base, Quests: map[uint32]QuestDefinition{26589: {}}}
	if err := InstallPrimevalRoadTown(a, &w, &q); err == nil || len(w.Areas) != 1 || len(q.Quests) != 1 {
		t.Fatal("partial install on quest collision")
	}
	delete(q.Quests, 26589)
	if err := InstallPrimevalRoadTown(a, &w, &q); err != nil {
		t.Fatal(err)
	}
	if len(w.Areas) != 3 || len(q.Quests) != 3 || w.Source.Checksum != base.Checksum || q.Source.Checksum != base.Checksum {
		t.Fatal("invalid overlay")
	}
	for i, x := range []uint16{380, 120} {
		room := w.Areas[AreaKey(269, uint32(i))]
		xx, yy, ok := room.PrimevalRoadLanding()
		if !ok || xx != x || yy != 214 || room.MinimumLevel != 115 || len(room.Portals) != 1 || room.Portals[0].Area != 1-uint32(i) {
			t.Fatalf("room %d landing (%d,%d) portal %v", i, xx, yy, room.Portals)
		}
	}
	for id, d := range q.Quests {
		if !d.PrimevalRoadActive() || d.PrimevalRoadStart(269, 0) != (id == 26589) || d.PrimevalRoadStart(38, 1) != (id != 26589) {
			t.Errorf("bad quest %d", id)
		}
	}
	npc := q.Quests[26588]
	if !roadInts(section(npc.Script.Cells, "[int data]"), 400001890, 2000, 2000) || !roadInts(npc.ObjectiveCells, 269, 0, 0, 0, 2651, 2170) {
		t.Fatal("NPC range projection")
	}
	if (QuestDefinition{ID: 26588, IsEvent: true}).PrimevalRoadActive() {
		t.Fatal("quest id without an installed event was activated")
	}
}
