package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestRedMine567Actual(t *testing.T) {
	p, d := os.Getenv("DNF_TEST_CONQUEST_CACHE"), os.Getenv("DNF_TEST_RED_MINE_SOURCE")
	if p == "" || d == "" {
		t.Skip("exact local source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportRedMine567(a, d)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Dungeons) != 12 || len(r.RewardDefinitions) != 12 || len(r.BindDefinitions) != 41 {
		t.Fatalf("rules length %d %d %d", len(r.Dungeons), len(r.RewardDefinitions), len(r.BindDefinitions))
	}
	for _, p := range r.Presets {
		for _, tier := range p {
			for _, v := range tier {
				d := r.Dungeons[v.Dungeon]
				if d.ClearMap == 0 || len(r.Exits[v.Dungeon]) == 0 || len(v.Gimmick) == 0 || len(v.Fortune) == 0 {
					t.Fatalf("invalid route %+v", v)
				}
			}
		}
	}
}
func TestRedMineWeek567(t *testing.T) {
	z := time.FixedZone("CN", 8*3600)
	a, i := RedMineWeek567(time.Date(2026, 12, 31, 5, 59, 59, 0, z))
	b, j := RedMineWeek567(time.Date(2026, 12, 31, 6, 0, 0, 0, z))
	if b-a != 7 || (i+1)%10 != j {
		t.Fatal(a, b, i, j)
	}
}
