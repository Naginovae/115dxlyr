package catalog

import (
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestDestiny3Dungeon(t *testing.T) {
	cache := os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if cache == "" {
		t.Skip("set DNF_TEST_DESTINY3_CACHE to the destiny III cache")
	}
	a, err := pvf.OpenInspectionCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	d, err := ImportDestiny3Dungeon(a)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != 400002337 || d.ID == DestinyDungeonID || d.MinimumLevel != 115 ||
		!d.NoFatigue || !d.NoExperience || len(d.EntryCosts) != 0 || d.Start != d.Boss || len(d.Rooms) != 1 {
		t.Fatal("unexpected destiny III entry rules")
	}
	room := d.Rooms[0]
	if room.ID != 400007730 || len(room.Monsters) != 2 ||
		room.Monsters[0].Template != 407005622 || room.Monsters[1].Template != 500000186 ||
		room.Monsters[0].Rank != 3 || room.Monsters[1].Rank != 3 {
		t.Fatal("unexpected destiny III start map or monsters")
	}
	for _, tc := range []struct {
		tag   string
		value int32
	}{
		{"[dungeon]", DestinyDungeonID},
		{"[monster]", 407003951},
		{"[map index]", 400005147},
	} {
		start := room.Source
		start.Cells = slices.Clone(start.Cells)
		section(start.Cells, tc.tag)[0].Value = tc.value
		if _, err := projectDestiny3Dungeon(d.Source, start); err == nil {
			t.Errorf("accepted legacy %s", tc.tag)
		}
	}
	legacy := d.Source
	legacy.Cells = slices.Clone(legacy.Cells)
	section(legacy.Cells, "[dungeon mode script]")[0].Text = "DecisionsUntoDestiny2"
	if _, err := projectDestiny3Dungeon(legacy, room.Source); err == nil {
		t.Fatal("accepted previous event mode")
	}
}
