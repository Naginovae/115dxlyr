package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestDungeonFameRows567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("actual current PVF cache")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rows, audit, e := ImportDungeonFameRows567(a)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("actual lookup coverage: %+v total=%d", audit, len(rows))
	m := MissingDungeonFame567
	for id, want := range map[uint32][5]uint32{
		100005062: {34749, m, m, m, m}, 100005063: {33249, m, m, m, m}, 100005064: {0, 33249, 44929, 55950, 63257}, 100005065: {33249, m, m, m, m},
		100004530: uniformDungeonFame567(71179), 100004531: uniformDungeonFame567(71179), 100000755: uniformDungeonFame567(44929), 100004698: uniformDungeonFame567(60153), 100005125: uniformDungeonFame567(98455), 100005121: uniformDungeonFame567(98455), 100004097: {47684, 47684, m, m, m},
		400002192: {42821, 1000000, 1000000, 1000000, 1000000},
	} {
		if got, ok := rows[id]; !ok || got != want {
			t.Fatalf("%d got=%v want=%v", id, got, want)
		}
	}
	before := len(rows)
	added, conflicts := rows.AddRuntimeAliases(map[uint32][]uint32{100005064: {999999}, 400009991: {44888, 44888}, 400009992: {1, 2}})
	if added != 1 || conflicts != 1 || len(rows) != before+1 || rows[400009991] != uniformDungeonFame567(44888) || rows[100005064][0] != 0 {
		t.Fatal("runtime alias changed authored gate")
	}
}
