package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestMiracleNoteCatalog(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("needs the CN script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	note, err := ImportMiracleNote(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(note.Items) != 23 || len(note.Hurdles) != 27 || note.Hurdles[0] != (MiracleStep{Goal: 200, Item: 490041969, Count: 1000}) || note.Hurdles[26].Goal != 10100 || note.Tasks[5][7].Goal != 136 || note.Discoveries[6][8].Goal != 5049 {
		t.Fatal("unexpected exploration note tables")
	}
	boxes := map[uint32]Item{}
	if err := note.BindBoxes(boxes); err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 10 || boxes[490041637].MinimumLevel != 110 || boxes[490041701].ID != 0 || note.DailyGoals != [4]int{2, 16, 60, 3} {
		t.Fatal("unexpected local reward handlers")
	}
	if !roadInts(section(note.Items[490041705].Source.Cells, "[cera]"), 1, 15, 1000, 2) || !roadInts(section(boxes[490041705].Source.Cells, "[etc]"), 1, 15, 1000, 2) {
		t.Fatal("unexpected source change")
	}
	if groups, err := ActivityBoosterGroups(boxes[490041690].Source); err != nil || len(groups) != 4 {
		t.Fatal("contracts", groups, err)
	}
}
