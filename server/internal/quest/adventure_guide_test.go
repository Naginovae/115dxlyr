package quest

import (
	"bytes"
	"encoding/hex"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestAdventureGuideDirectFinishGuards(t *testing.T) {
	ctx := t.Context()
	s, store, src := gateSession(t)
	request, err := hex.DecodeString("22004d59ffff0100ffff000000000000")
	if err != nil {
		t.Fatal(err)
	}
	d := catalog.QuestDefinition{
		ID: 22861, Grade: "[adventure guide]", Kind: "[no conditions]", MinimumLevel: 115, MaximumLevel: 10000,
		Jobs: []string{"[all]"}, GrowTypes: []int32{-1}, ExposedByNPC: -1,
		Script: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[reward type]"}, {Type: 6, Text: "[none]"}}},
	}
	reject := func(def catalog.QuestDefinition, data []byte) {
		t.Helper()
		s.Catalog.Quests[d.ID] = def
		if _, err := s.Handle(34, data); err == nil {
			t.Fatalf("unexpected direct completion %d", def.ID)
		}
		if states, err := store.Quests(ctx, s.Role.ID, src); err != nil || len(states) != 0 {
			t.Fatalf("rejected guide changed progress: %v %v", states, err)
		}
	}
	if err := store.MarkTutorialComplete(ctx, s.Role.ID, src); err != nil {
		t.Fatal(err)
	}
	s.Role.Level = 115
	reject(d, request) // A stale session cannot override the stored level.
	if _, _, err := store.AddExperience(ctx, s.Role.ID, "guide", 100, func(uint64) byte { return 115 }); err != nil {
		t.Fatal(err)
	}
	bad := bytes.Clone(request)
	bad[6] = 0
	reject(d, bad)
	changed := d
	changed.Kind = "[clear map]"
	reject(changed, request)
	changed = d
	changed.RewardCells = []pvf.Token{{Type: 0, Value: 50}}
	reject(changed, request)
	changed = d
	changed.PrerequisiteGroups = [][]uint32{{1}}
	reject(changed, request)
	changed = d
	changed.Script.Cells = []pvf.Token{{Type: 3, Text: "[reward type]"}, {Type: 6, Text: "[gold]"}}
	reject(changed, request)
	changed = d
	changed.Grade = "[side]"
	reject(changed, request)
	s.Catalog.Quests[d.ID] = d
	for range 2 {
		packets, err := s.Handle(34, request)
		if err != nil || len(packets) != 3 || packets[0].ID != 34 || packets[0].Kind != 1 ||
			!bytes.Equal(packets[0].Body, []byte{1, 0x4d, 0x59, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) ||
			packets[1].ID != 342 || !bytes.Equal(packets[1].Body, []byte{1, 0, 0, 0, 0x4d, 0x59, 0, 0}) || packets[2].ID != 21 {
			t.Fatal("guide acknowledgement or refresh incorrect", packets, err)
		}
	}
	receipt, err := store.FinishQuest(ctx, s.Role.ID, 22861, src, catalog.QuestReward{Experience: 500, Gold: 400}, nil)
	if err != nil || receipt.Quest != 22861 || receipt.Total != 100 || receipt.Level != 115 || receipt.Gold != 0 || receipt.Experience != 0 || receipt.Applied {
		t.Fatal("guide replay received a reward", receipt, err)
	}
}
