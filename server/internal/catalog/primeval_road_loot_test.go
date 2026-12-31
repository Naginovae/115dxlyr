package catalog

import (
	"dnflocal/internal/pvf"
	"math/rand/v2"
	"os"
	"testing"
)

type roadLootRandom struct{ g *rand.Rand }

func (r roadLootRandom) NextInt(u int64) (int64, error) { return r.g.Int64N(u), nil }
func TestPrimevalRoadLoot(t *testing.T) {
	name := os.Getenv("DNF_TEST_565_CACHE")
	if name == "" {
		t.Skip("set DNF_TEST_565_CACHE for CN 56.5.15 event data")
	}
	a, e := pvf.OpenInspectionCache(name)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	l, e := ImportPrimevalRoadLoot(a)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(len(l.Items), len(l.Weapons), l.Gate, l.Primer)
	if len(l.Weapons) != 7 || l.Gate != 480 || l.Primer != 6250 || l.ExtraItem != 10362432 {
		t.Fatal("unexpected primeval loot configuration")
	}
	rnd := roadLootRandom{rand.New(rand.NewPCG(1, 2))}
	var weapon, extra, bonus bool
	for i := 0; i < 6000; i++ {
		m := byte(i % 6)
		roll, e := l.Roll(m, rnd)
		if e != nil || roll.Boss != l.Crack[m/3] || len(roll.Rewards) == 0 {
			t.Fatal(roll, e)
		}
		for j, r := range roll.Rewards {
			def, ok := l.Items[r.Item]
			if !ok || def.Kind == "[virtual]" || r.Count == 0 {
				t.Fatal(r)
			}
			if m >= 3 && j == 0 {
				tier, _, _ := ordinarySingleInt(def.Source.Cells, "[rarity]")
				if tier != 8 {
					t.Fatal(def.ID, tier)
				}
			}
			if def.Kind == "[weapon]" {
				weapon = true
			}
			if r.Item == l.ExtraItem {
				extra = true
			}
		}
		if len(roll.Rewards) >= 3 {
			bonus = true
		}
	}
	if !weapon || !extra || !bonus {
		t.Fatal(weapon, extra, bonus)
	}
	if _, e := l.Roll(6, rnd); e == nil {
		t.Fatal("invalid maze accepted")
	}
}
