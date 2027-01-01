package catalog

import (
	"os"
	"strings"
	"testing"

	"dnflocal/internal/pvf"
)

func TestApplyQuests567(t *testing.T) {
	oldpath, current := os.Getenv("DNF_TEST_565_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if oldpath == "" || current == "" {
		t.Skip("requires 56.5.15 and 56.7.15 CN catalogs")
	}
	open := func(path string) *pvf.Archive {
		a, err := pvf.OpenInspectionCache(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { a.Close() })
		return a
	}
	old, newer := open(oldpath), open(current)
	base := pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}
	w := WorldCatalog{Source: base, Areas: map[string]WorldArea{"38/1": {Town: 38, Area: 1, SeriaReturnWarp: true}}}
	q := QuestCatalog{Source: base, Quests: map[uint32]QuestDefinition{123: {ID: 123}, 23143: {ID: 23143}, 23157: {ID: 23157}, 26579: {ID: 26579}, 26585: {ID: 26585}, 26586: {ID: 26586}, 26587: {ID: 26587}}}
	if ApplyQuests567(&q, newer) == nil {
		t.Fatal("activated without installed town")
	}
	if err := InstallPrimevalRoadTown(old, &w, &q); err != nil {
		t.Fatal(err)
	}
	previous := q
	if ApplyQuests567(&q, old) == nil || len(q.Quests) != 10 || q.HiddenQuest567(26585) {
		t.Fatal("invalid overlay partially applied")
	}
	for range 2 {
		if err := ApplyQuests567(&q, newer); err != nil {
			t.Fatal(err)
		}
	}
	d := q.Quests[PrimevalRoadMaterialQuest]
	if len(q.Quests) != 4 || len(previous.Quests) != 10 || q.Source.Checksum != base.Checksum || q.Quests[123].ID != 123 || q.HiddenQuest567(123) ||
		previous.Quests[PrimevalRoadMaterialQuest].Kind != "[seek n meet npc]" || !d.RoadSeeking567() || !d.PrimevalRoadStart(269, 0) || d.PrimevalRoadStart(269, 1) {
		t.Fatal("incorrect selection or leaked change")
	}
	for _, id := range []uint32{23143, 23157, 26579, 26585, 26586, 26587} {
		if _, exists := q.Quests[id]; exists || !q.HiddenQuest567(id) || previous.HiddenQuest567(id) {
			t.Fatal("stale quest", id)
		}
	}
	mat, npc, err := QuestDelivery(d)
	if err != nil || len(mat) != 1 || mat[0].Template != RoadQuestItem || mat[0].Amount != 1 || npc != 0 {
		t.Fatal(mat, npc, err)
	}
}
