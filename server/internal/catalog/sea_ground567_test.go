package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

type seaExtreme567 bool

func (r seaExtreme567) NextInt(n int64) (int64, error) {
	if r {
		return n - 1, nil
	}
	return 0, nil
}
func TestSeaGround567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("actual source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := seaGroundTables567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(rules) != 3 || rules[100005065] != nil {
		t.Fatal("source drop table coverage")
	}
	expected := map[uint32]map[uint32]uint32{100005062: {10327281: 7, 10327282: 7, 10401415: 1}, 100005063: {10327284: 2, 10327285: 2, 10401346: 7, 10343724: 5, 10343725: 5, 100950221: 1}}
	for id, rule := range rules {
		for diff := byte(0); diff < 5; diff++ {
			d := Dungeon{ID: id, Difficulty: diff, seaGround567: rule}
			boss := Monster{Rank: 3, Team: 100}
			low, e := d.SeaGroundRewards567(boss, MonsterDefinition{}, seaExtreme567(false))
			if e != nil {
				t.Fatal(e)
			}
			counts := map[uint32]uint32{}
			for _, x := range low {
				counts[x.Item.ID] += x.Count
				if x.Item.Stackable && x.Item.StackLimit == 0 {
					t.Fatal("bad stack limit", x)
				}
			}
			if want := expected[id]; want != nil {
				for k, n := range want {
					if counts[k] != n {
						t.Fatalf("%d/%d low draw %v want %v", id, diff, counts, want)
					}
				}
				if len(counts) != len(want) {
					t.Fatal("extra reward", counts)
				}
			} else {
				if len(low) != 6 {
					t.Fatal("six gear draws", low)
				}
				weapons := 0
				for _, x := range low {
					if x.Item.Stackable || x.Count != 1 {
						t.Fatal("equipment", x)
					}
					if x.Item.Kind == "[weapon]" {
						weapons++
					}
				}
				if weapons != 3 {
					t.Fatal("weapon lanes", weapons)
				}
			}
			high, e := d.SeaGroundRewards567(boss, MonsterDefinition{}, seaExtreme567(true))
			if e != nil {
				t.Fatal(e)
			}
			if id == 100005064 && len(high) != 0 || id == 100005062 && len(high) != 1 || id == 100005063 && len(high) != 8 {
				t.Fatalf("%d high draw count %d", id, len(high))
			}
			dead, e := d.SeaGroundRewards567(Monster{Rank: 3, Team: 0}, MonsterDefinition{}, seaExtreme567(false))
			if e != nil || len(dead) != 0 {
				t.Fatal("friendly drop", dead, e)
			}
			ordinary, e := d.SeaGroundRewards567(Monster{Rank: 0, Team: 100}, MonsterDefinition{}, seaExtreme567(false))
			if e != nil {
				t.Fatal(e)
			}
			if id == 100005064 && len(ordinary) != 0 {
				t.Fatal("normal monster gear")
			}
			if diff == 0 {
				t.Logf("%d: slots=%d low boss=%v high=%d ordinary=%d", id, len(rule.slots), counts, len(high), len(ordinary))
			}
		}
	}
}
