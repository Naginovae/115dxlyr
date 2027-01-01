package catalog

import (
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/pvf"
)

func TestArtifactAvatar567Eligibility(t *testing.T) {
	eq := &PVFEquipmentLookup{cache: make(map[uint32]pvfEquipmentCacheEntry)}
	slots := [8]uint32{1, 2, 3, 4, 5, 6, 7, 8}
	for i, id := range slots {
		it := Item{ID: id, Kind: artifactParts567[i], Source: Script{Cells: []pvf.Token{
			{Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[swordman]"}, {Type: 6, Text: "[demonic swordman]"},
			{Type: 3, Text: "[/usable job]"}, {Type: 3, Text: "[minimum level]"}, {Value: 10},
			{Type: 3, Text: "[correction equipped level]"}, {Value: -2},
			{Type: 3, Text: "[unique avatar type]"}, {Value: 0},
		}}}
		eq.cache[id] = pvfEquipmentCacheEntry{item: it, done: true, ok: true}
	}
	check := func(name string, job, level byte, ids [8]uint32, want int8) {
		t.Helper()
		if got, ok := eq.ArtifactAvatar567(job, level, ids); got != want || ok != (want >= 0) {
			t.Fatalf("%s: got (%d,%v), want %d", name, got, ok, want)
		}
	}
	check("type zero", 0, 8, slots, 0)
	check("shared job", 9, 115, slots, 0)
	check("wrong job", 11, 115, slots, -1)
	check("unknown job", 255, 115, slots, -1)
	check("low level", 0, 7, slots, -1)
	check("zero level", 0, 0, slots, -1)
	for i := range slots {
		missing := slots
		missing[i] = 0
		check("missing", 0, 115, missing, -1)
		missing[i] = 999
		check("unknown", 0, 115, missing, -1)
		missing[i] = slots[(i+1)%len(slots)]
		check("wrong part", 0, 115, missing, -1)
	}
	entry := eq.cache[4]
	base := entry.item.Source.Cells
	for _, malformed := range [][]pvf.Token{
		base[:8],
		append(base[:8:8], pvf.Token{Type: 3, Text: "[effect part set index]"}, pvf.Token{Value: 1000}),
		append(base[:9:9], pvf.Token{Value: -1}),
		append(base[:9:9], pvf.Token{Value: 128}),
		append(base[:9:9], pvf.Token{Type: 2, Number: 0}),
		append(base[:9:9], pvf.Token{Value: 0}, pvf.Token{Value: 0}),
		append(base, base[8:]...),
		append(base, pvf.Token{Type: 3, Text: "[usable job]"}, pvf.Token{Type: 6, Text: "[all]"}),
	} {
		entry.item.Source.Cells = malformed
		eq.cache[4] = entry
		check("invalid fields", 0, 115, slots, -1)
	}
}

func TestArtifactAvatar567Catalog(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to the permanent CN catalogs")
	}
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		cache = filepath.Join(dir, "scripts.db")
	}
	a, err := pvf.OpenInspectionCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	raw, err := a.Tokens("list/character.lst")
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := ParseIndex(raw)
	if err != nil || len(jobs) != len(artifactJobs567) {
		t.Fatalf("character index: %v, count %d", err, len(jobs))
	}
	for _, row := range jobs {
		cells, err := a.Tokens(row.Path)
		tag := section(cells, "[job]")
		if err != nil || int(row.ID) >= len(artifactJobs567) || len(tag) != 1 || tag[0].Text != artifactJobs567[row.ID] {
			t.Fatalf("character %d: %v, job %v", row.ID, err, tag)
		}
	}
	eq, err := NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	// The eight actual space 3 slots after opening 490042626 and re-equipping
	// the coat, plus the other three swordman artifact families in the PVF.
	angel := [8]uint32{401550235, 401560163, 401570127, 401500203, 401510172, 401540172, 401520151, 401530138}
	for want, ids := range map[int8][8]uint32{
		0:  {401550200, 401560131, 401570102, 401500166, 401510139, 401540136, 401520115, 401530109},
		14: angel,
		28: {401550323, 401560236, 401570197, 401500295, 401510252, 401540253, 401520227, 401530211},
		45: {401550635, 401560488, 401570460, 401500576, 401510512, 401540521, 401520494, 401530470},
	} {
		if got, ok := eq.ArtifactAvatar567(0, 115, ids); got != want || !ok {
			t.Fatalf("set %d: got (%d,%v)", want, got, ok)
		}
		if want != 14 {
			ids[3] = angel[3]
			if got, ok := eq.ArtifactAvatar567(0, 115, ids); ok || got != -1 {
				t.Fatalf("mixed %d and 14: got (%d,%v)", want, got, ok)
			}
		}
	}
	if _, ok := eq.ArtifactAvatar567(11, 115, angel); ok {
		t.Fatal("allowed swordman outfit on at swordman")
	}
	angel[3] = 0
	if _, ok := eq.ArtifactAvatar567(0, 115, angel); ok {
		t.Fatal("allowed angel without its coat")
	}
}
