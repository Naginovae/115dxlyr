package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dnflocal/internal/pvf"
)

func ascension567Cache(t *testing.T) *pvf.Archive {
	t.Helper()
	path := os.Getenv("DNF_TEST_567_CACHE")
	if path == "" {
		path = filepath.Join("..", "..", "catalogs", "cn-permanent", "events-56715.db")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Skip("set DNF_TEST_567_CACHE to the 56.7.15 event overlay")
		}
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func TestAscension567Catalog(t *testing.T) {
	a := ascension567Cache(t)
	base := pvf.ArchiveSnapshot{Checksum: strings.Repeat("b", 64)}
	w := WorldCatalog{Source: base, Areas: map[string]WorldArea{"38/1": {Town: 38, Area: 1, SeriaReturnWarp: true}}}
	q := QuestCatalog{Source: base, Quests: map[uint32]QuestDefinition{}}
	g := Gameplay{Source: base, Items: map[uint32]Item{}}
	if InstallAscension567(a, &w, &q, &g) == nil {
		t.Fatal("accepted missing Seria")
	}
	gate, err := ReadScript(a, roadSeriaMap)
	if err != nil {
		t.Fatal(err)
	}
	w.Areas["38/1"] = WorldArea{Town: 38, Area: 1, SeriaReturnWarp: true, ImportedScripts: []Script{gate}}
	q.Quests[26608] = QuestDefinition{}
	if InstallAscension567(a, &w, &q, &g) == nil || len(w.Areas) != 1 || len(q.Quests) != 1 || len(g.Items) != 0 {
		t.Fatal("partial install on quest collision")
	}
	delete(q.Quests, 26608)
	g.Items[ascensionItem567] = Item{Kind: "[material]"}
	if InstallAscension567(a, &w, &q, &g) == nil || len(w.Areas) != 1 || len(q.Quests) != 0 || g.Items[ascensionItem567].Kind != "[material]" {
		t.Fatal("partial install on item collision")
	}
	delete(g.Items, ascensionItem567)
	if err := InstallAscension567(a, &w, &q, &g); err != nil {
		t.Fatal(err)
	}
	if len(w.Areas) != 3 || len(q.Quests) != 4 || len(g.Items) != 1 || w.Source.Checksum != base.Checksum || q.Source.Checksum != base.Checksum || g.Source.Checksum != base.Checksum {
		t.Fatal("bad overlay")
	}
	for i, pos := range [][2]uint16{{159, 411}, {692, 360}} {
		r := w.Areas[AreaKey(277, uint32(i))]
		x, y, ok := r.Ascension567Landing()
		if !ok || x != pos[0] || y != pos[1] || len(r.Portals) != 1 || r.Portals[0].Town != 277 || r.Portals[0].Area != 1-uint32(i) || roadNPC(r.Map, 400001914-int32(i)) == nil {
			t.Fatalf("invalid area %d", i)
		}
		r.Walkable = nil
		if _, _, ok := r.Ascension567Landing(); ok {
			t.Fatal("accepted unreachable landing")
		}
	}
	item := g.Items[490045100]
	if !item.Stackable || item.StackLimit != 2 || item.Kind != "[quest]" || !roadInts(q.Quests[26607].RewardCells, 490045100, 2, 0, 0) || !roadInts(q.Quests[26608].ObjectiveCells, 490045100, 2, 400001914) {
		t.Fatal("delivery mismatch")
	}
	scripts := map[uint32]Script{}
	for id, d := range q.Quests {
		scripts[id] = d.Script
		if !d.Ascension567Active() || d.MinimumLevel != 115 || d.IsEvent || (id > 26606 && !slices.Equal(d.Prerequisites, []uint32{id - 1})) {
			t.Fatalf("quest %d %+v", id, d)
		}
	}
	if (QuestDefinition{ID: 26606, Grade: "[episode]"}).Ascension567Active() {
		t.Fatal("activated an uninstalled episode")
	}
	move, err := textSingleBlock(scripts[26606].Cells, "move to dungeon")
	if err != nil {
		t.Fatal(err)
	}
	trigger := section(move, "[type]")
	trigger[0].Text = "complete"
	if _, err := ascensionQuests567(scripts); err == nil {
		t.Fatal("accepted the wrong cinematic trigger")
	}
	trigger[0].Text = "accept"
	section(scripts[26609].Cells, "[pre required quest]")[0].Value = 26606
	if _, err := ascensionQuests567(scripts); err == nil {
		t.Fatal("accepted a skipped quest")
	}
}

func TestAscension567BaseCatalog(t *testing.T) {
	base := os.Getenv("DNF_TEST_567_BASE")
	if base == "" {
		t.Skip("set DNF_TEST_567_BASE to the CN base catalog directory")
	}
	a := ascension567Cache(t)
	w, err := LoadWorld(filepath.Join(base, "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	q, err := LoadQuests(filepath.Join(base, "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	g, err := LoadGameplay(filepath.Join(base, "gameplay.json"), w.Source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallAscension567(a, &w, &q, &g); err != nil {
		t.Fatal(err)
	}
	for id := uint32(26606); id <= 26609; id++ {
		r, err := QuestRewards(g.Rules["n_quest/questparameter.etc"], q.Quests[id], 115, 0, 1, g)
		if err != nil {
			t.Fatalf("quest %d: %v", id, err)
		}
		if id == 26607 {
			if len(r.Items) != 1 || r.Items[0].Template != 490045100 || r.Items[0].Amount != 2 || r.Items[0].Kind != "[quest]" {
				t.Fatalf("bad 26607 reward %+v", r)
			}
		} else if len(r.Items) != 0 {
			t.Fatalf("unexpected quest %d reward %+v", id, r)
		}
	}
}
