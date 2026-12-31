package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

func TestCNCacheQuestCoverage(t *testing.T) {
	q := catalog.QuestCatalog{Quests: map[uint32]catalog.QuestDefinition{}}
	for _, id := range []uint32{1, 2, 3} {
		q.Quests[id] = catalog.QuestDefinition{ID: id, Grade: "[epic]", Kind: "[clear map]",
			ObjectiveCells: []pvf.Token{{Value: 101}}}
	}
	q.Quests[4] = catalog.QuestDefinition{ID: 4, Kind: "[custom objective]"}
	d := catalog.Dungeons{Dungeons: []catalog.Dungeon{
		{QuestID: 1, Rooms: []catalog.Room{{ID: 101}}},
		{QuestID: 1, Rooms: []catalog.Room{{ID: 101}}},
		{QuestID: 2, Rooms: []catalog.Room{{ID: 103, LayerRooms: []catalog.Room{{ID: 101}}}}},
		{QuestID: 3, Rooms: []catalog.Room{{ID: 102}}},
		{Rooms: []catalog.Room{{ID: 101}}},
	}}
	got := questCoverage(q, d, 115)
	if got.Matched != 2 || got.Recognized != 3 || got.EpicClear != 3 || !slices.Equal(got.Missing, []uint32{3}) ||
		got.Story != 4 || got.Ordinary != 1 || !slices.Equal(got.Unrecognized["[custom objective]"], []uint32{4}) {
		t.Fatalf("unexpected quest coverage: %+v", got)
	}
}

func TestCNMergedCatalog(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to the generated CN catalogs")
	}
	file := func(name string) string { return filepath.Join(dir, name) }
	if _, err := os.Stat(file("scripts.db")); os.IsNotExist(err) {
		t.Skip("PVF-only catalog")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(file("scripts.db"))
	check(err)
	defer a.Close()
	source := a.Snapshot().Checksum
	c, err := catalog.LoadStarter(file("starter.json"), source)
	check(err)
	intros, err := catalog.LoadDungeons(file("tutorial-dungeons.json"), source)
	check(err)
	if len(c.Professions) != 18 || len(intros.Dungeons) != 18 {
		t.Fatalf("professions=%d tutorials=%d", len(c.Professions), len(intros.Dungeons))
	}
	for _, p := range c.Professions {
		s, err := tutorial.New(c, intros, p.ID, 1)
		check(err)
		if s.Room.ID == 0 || (p.ID == 9 && s.Room.ID != 61007) || (p.ID == 10 && s.Room.ID != 61014) {
			t.Fatalf("unexpected tutorial entry job=%d room=%d", p.ID, s.Room.ID)
		}
	}
	q, err := catalog.LoadQuests(file("quests.json"))
	check(err)
	d, err := catalog.LoadDungeons(file("quest-dungeons.json"), source)
	check(err)
	r := questCoverage(q, d, 115)
	if q.Source.Checksum != source || r.Definitions != 2912 || r.Recognized < 2236 ||
		r.EpicClear != 615 || r.Matched < 612 || r.Ordinary < 200 {
		t.Fatalf("unexpected coverage: %d quests, %d recognized, %d/%d epic maps, %d ordinary",
			r.Definitions, r.Recognized, r.Matched, r.EpicClear, r.Ordinary)
	}
	t.Logf("%d quests, %d recognized objectives, %d/%d epic maps, missing %v, %d story and %d ordinary mazes",
		r.Definitions, r.Recognized, r.Matched, r.EpicClear, r.Missing, r.Story, r.Ordinary)
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(file("items.db"))+"?mode=ro")
	check(err)
	defer db.Close()
	var hash string
	check(db.QueryRow("SELECT value FROM meta WHERE key='source'").Scan(&hash))
	if hash != source {
		t.Fatal("item source mismatch")
	}
	for _, id := range []uint32{3037, 401040140} {
		it, err := catalog.IndexedAdminItem(t.Context(), db, id)
		check(err)
		if it.Kind == "" || it.Stackable != (id == 3037) || (id == 401040140 && it.Durability != 48) {
			t.Fatalf("item %d has invalid fields", id)
		}
		if _, ok := a.FindFile(it.Source.Path); !ok {
			t.Fatalf("item %d missing script %q", id, it.Source.Path)
		}
	}
}
