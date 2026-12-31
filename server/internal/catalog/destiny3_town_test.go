package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dnflocal/internal/pvf"
)

func TestDestiny3TownSeriaPlacement(t *testing.T) {
	gate := Script{Path: roadSeriaMap, Cells: []pvf.Token{
		{Type: 3, Text: "[NPC]"},
		{Value: 2}, {Type: 6, Text: "[right]"}, {Value: 556}, {Value: 133}, {},
		{Value: 400001876}, {Type: 6, Text: "[left]"}, {Value: 710}, {Value: 146}, {},
		{Type: 3, Text: "[/NPC]"},
	}}
	for _, pos := range [][2]int32{{710, 146}, {461, 275}} {
		row := roadNPC(gate, 400001876)
		row[2].Value, row[3].Value = pos[0], pos[1]
		p, err := destiny3SeriaPlacement(gate)
		if err != nil || !slices.Equal(roadNPC(p, 400001876), row) || len(p.Cells) != 7 || roadNPC(p, 2) != nil {
			t.Fatalf("failed to isolate the source position %v: %v", pos, err)
		}
	}
	gate.Cells[6].Value = 400001886
	if _, err := destiny3SeriaPlacement(gate); err == nil {
		t.Fatal("accepted an unrelated NPC")
	}
}

func TestDestiny3TownLanding(t *testing.T) {
	a := WorldArea{Town: 261, Walkable: [][4]int32{{315, 337, 700, 50}}}
	a.Map.Cells = []pvf.Token{{Type: 3, Text: "[move map start position]"}, {Value: 672}, {Value: 357}, {}}
	if x, y, ok := a.Destiny3Landing(); !ok || x != 672 || y != 357 {
		t.Fatalf("bad landing %d,%d", x, y)
	}
	a.Map.Cells[2].Value = 215 // NPC height, outside the player's walkable area.
	if _, _, ok := a.Destiny3Landing(); ok {
		t.Fatal("accepted off-map spawn")
	}
	a.Map.Cells[2].Value = 357
	a.Town = 135
	if _, _, ok := a.Destiny3Landing(); ok {
		t.Fatal("legacy town treated as destiny III")
	}
	if (QuestDefinition{ID: 26585, IsEvent: true}).Destiny3Active() {
		t.Fatal("quest ID alone enabled event")
	}
}

func TestDestiny3TownInstall(t *testing.T) {
	cache := os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if cache == "" {
		t.Skip("set DNF_TEST_DESTINY3_CACHE for the 2026 event cache")
	}
	a, err := pvf.OpenInspectionCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	base := pvf.ArchiveSnapshot{Checksum: strings.Repeat("d", 64)}
	w := WorldCatalog{Source: base, Areas: map[string]WorldArea{"38/1": {Town: 38, Area: 1, SeriaReturnWarp: true}}}
	q := QuestCatalog{Source: base, Quests: map[uint32]QuestDefinition{}}
	if dir := os.Getenv("DNF_TEST_CATALOG_DIR"); dir != "" {
		if w, err = LoadWorld(filepath.Join(dir, "world.json")); err != nil {
			t.Fatal(err)
		}
		if q, err = LoadQuests(filepath.Join(dir, "quests.json")); err != nil {
			t.Fatal(err)
		}
	}
	if path := os.Getenv("DNF_TEST_565_CACHE"); path != "" {
		road, err := pvf.OpenInspectionCache(path)
		if err != nil {
			t.Fatal(err)
		}
		defer road.Close()
		if err = InstallPrimevalRoadTown(road, &w, &q); err != nil {
			t.Fatal(err)
		}
	}
	areas, towns, quests, checksum := len(w.Areas), len(w.Towns), len(q.Quests), w.Source.Checksum
	seria := w.Areas["38/1"]
	seria.ImportedScripts = append(seria.ImportedScripts, Script{Path: "existing/event.map"})
	w.Areas["38/1"] = seria
	q.Quests[26587] = QuestDefinition{}
	if err := InstallDestiny3Town(a, &w, &q); err == nil || len(w.Areas) != areas || len(w.Towns) != towns ||
		len(q.Quests) != quests+1 || len(w.Areas["38/1"].ImportedScripts) != len(seria.ImportedScripts) {
		t.Fatal("quest collision partially installed the town")
	}
	delete(q.Quests, 26587)
	if err := InstallDestiny3Town(a, &w, &q); err != nil {
		t.Fatal(err)
	}
	if len(w.Areas) != areas+1 || len(w.Towns) != towns+1 || len(q.Quests) != quests+3 ||
		w.Source.Checksum != checksum || q.Source.Checksum != checksum {
		t.Fatal("unexpected changes to the base catalogs")
	}
	imports := w.Areas["38/1"].ImportedScripts
	gate, err := ReadScript(a, roadSeriaMap)
	if err != nil || len(imports) != len(seria.ImportedScripts)+1 || imports[len(imports)-2].Path != "existing/event.map" ||
		!slices.Equal(roadNPC(imports[len(imports)-1], 400001876), roadNPC(gate, 400001876)) {
		t.Fatalf("Seria overlay no longer matches the source: %v", err)
	}
	area := w.Areas["261/0"]
	x, y, ok := area.Destiny3Landing()
	guide := roadNPC(area.Map, 400001877)
	if !ok || x != 672 || y != 357 || area.MinimumLevel != 115 || area.Kind != "[dungeon gate]" ||
		len(area.Walkable) != 7 || len(guide) != 5 || !roadInts(guide[2:], 800, 215, 0) {
		t.Fatalf("invalid destiny III town, landing %d,%d", x, y)
	}
	for id := uint32(26585); id <= 26587; id++ {
		d := q.Quests[id]
		if !d.Destiny3Active() || d.PrimevalRoadActive() || d.Destiny3Start(38, 1) != (id != 26587) ||
			d.Destiny3Start(261, 0) != (id == 26587) || d.Destiny3Start(135, 0) ||
			d.MinimumLevel != 115 || !roadInts(d.RewardCells, 0, 100) {
			t.Fatalf("invalid quest gates for %d", id)
		}
		if id > 26585 && (len(d.PrerequisiteGroups) != 1 || !slices.Equal(d.PrerequisiteGroups[0], []uint32{id - 1})) {
			t.Fatalf("invalid prerequisite for %d", id)
		}
	}
	if !roadInts(q.Quests[26586].ObjectiveCells, 400001877) || !roadInts(q.Quests[26587].ObjectiveCells, 400002337, -1) {
		t.Fatal("quest objectives diverged from the event")
	}
	hasRoadNPCs := slices.ContainsFunc(imports, func(s Script) bool {
		return roadNPC(s, 400001886) != nil && roadNPC(s, 400001908) != nil
	})
	if os.Getenv("DNF_TEST_565_CACHE") != "" && (!q.Quests[PrimevalRoadIntro].PrimevalRoadActive() || !hasRoadNPCs) {
		t.Fatal("overwrote primeval road in Seria")
	}
	scripts := map[uint32]Script{26585: q.Quests[26585].Script, 26586: q.Quests[26586].Script, 26587: q.Quests[26587].Script}
	last := scripts[26587]
	last.Cells = slices.Clone(last.Cells)
	section(last.Cells, "[int data]")[0].Value = DestinyDungeonID
	scripts[26587] = last
	if _, err := destiny3QuestChain(scripts); err == nil {
		t.Fatal("accepted a quest targeting the previous event dungeon")
	}
}
