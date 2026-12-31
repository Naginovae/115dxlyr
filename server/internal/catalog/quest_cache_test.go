package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/pvf"
)

func TestQuestLevelRangeKeepsRepeatedGates(t *testing.T) {
	for _, tc := range []struct {
		input string
		valid bool
	}{
		{"[level] 90 100", true},
		{"[level] 90 100 [other] 4 [level] 90 100", true},
		{"[level] 90 100 [level] 90 110", false},
		{"[level] 90 [level] 100", false},
		{"[level] 90 100 [level]", false},
		{"[level] 90 100 90 100", false},
		{"[level] 100 90", false},
		{"[level] -1 100", false},
		{"[other] 90 100", false},
	} {
		cells, err := tokenizeTextScript(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi, ok := questLevelRange(cells)
		if ok != tc.valid || ok && (lo != 90 || hi != 100) {
			t.Errorf("%q: level range %d..%d, valid=%t", tc.input, lo, hi, ok)
		}
	}
}

// Exercise the full import without committing any local scripts or catalogs.
func TestCNQuestCacheRoundTrip(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if filename == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to a merged CN scripts.db")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(filename)
	check(err)
	defer a.Close()
	q, err := ImportQuests(a)
	check(err)
	rows, err := ParseIndex(q.Index.Cells)
	check(err)
	if len(rows) != len(q.Quests) {
		t.Fatalf("imported %d of %d indexed quests", len(q.Quests), len(rows))
	}
	for _, row := range rows {
		d := q.Quests[row.ID]
		if d.ID != row.ID || len(d.Script.Cells) == 0 || d.Kind == "" || len(d.Pending) != 0 {
			t.Fatalf("incomplete quest %d (%s): %v", row.ID, row.Path, d.Pending)
		}
	}
	b, err := json.Marshal(q)
	check(err)
	out := filepath.Join(t.TempDir(), "quests.json")
	check(os.WriteFile(out, b, 0600))
	loaded, err := LoadQuests(out)
	check(err)
	if !reflect.DeepEqual(q.Quests, loaded.Quests) {
		t.Fatal("quest definitions changed on reload")
	}
	title := loaded.Quests[8907]
	if title.MinimumLevel != 90 || title.MaximumLevel != 100 || len(sectionCellGroups(title.Script.Cells, "[level]")) != 2 {
		t.Fatal("quest 8907 lost a level gate")
	}
	g := Gameplay{Source: q.Source, Items: make(map[uint32]Item)}
	check(g.ImportQuestEquipment(a, loaded))
	pending, err := g.ImportQuestStackables(a, loaded)
	check(err)
	rules, err := ReadScript(a, "n_quest/questparameter.etc")
	check(err)
	for _, tc := range []struct {
		growth byte
		items  int
	}{{0, 0}, {1, 6}} {
		r, err := QuestRewards(rules, loaded.Quests[3145], 2, 0, tc.growth, g)
		check(err)
		if r.Experience != 1200 || len(r.Items) != tc.items {
			t.Fatalf("unexpected quest 3145 rewards at growth %d: %+v", tc.growth, r)
		}
	}
	t.Logf("quests=%d reward templates=%d unresolved rewards=%d", len(loaded.Quests), len(g.Items), len(pending))
}
