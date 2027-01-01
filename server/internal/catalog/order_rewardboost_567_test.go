package catalog

import (
	"math/rand"
	"testing"
)

type boostTestRand struct{ *rand.Rand }

func (r boostTestRand) NextInt(n int64) (int64, error) { return r.Int63n(n), nil }
func TestNativeOrderBoostAndOmen(t *testing.T) {
	g := Gameplay{}
	b, err := loadNativeBoost(&g)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Items) < 800 {
		t.Fatal(len(g.Items))
	}
	l := OrderLoot{native: b}
	for id, r := range b.Tables {
		sum := 0
		for _, a := range r.Additional {
			sum += a.Probability
		}
		if sum != 1000000 {
			t.Fatal(id, sum)
		}
		for m := range r.Fixed {
			for seed := int64(0); seed < 500; seed++ {
				rr := boostTestRand{rand.New(rand.NewSource(seed))}
				out, err := b.roll(Dungeon{ID: id, MazeIndex: m}, rr, OrderLootRoll{})
				if err != nil || len(out.Rewards) == 0 || len(out.Rewards) > 255 || out.RewardBoostIndex == 0 {
					t.Fatal(id, m, seed, out, err)
				}
				for _, reward := range out.Rewards {
					if item, ok := g.Items[reward.Item]; !ok || reward.Count == 0 || item.ID == 0 {
						t.Fatal(reward)
					}
				}
			}
		}
	}
	before := OrderOmenProgress{Clears: 29}
	dec, loot, err := l.PrepareOmen(before, &orderRolls{999999, 0})
	if err != nil || dec.After.Held[0] != 10416150 || !dec.After.First || dec.After.Clears != 30 || len(loot) != 0 {
		t.Fatal(dec, loot, err)
	}
	after := dec.After
	for i, want := range []uint32{10417545, 10417552, 10417571} {
		dec, _, err = l.PrepareOmen(after, &orderRolls{0, 0})
		if err != nil || dec.After.Held[i+1] != want {
			t.Fatal(dec, err)
		}
		after = dec.After
	}
	dec, loot, err = l.PrepareOmen(after, boostTestRand{rand.New(rand.NewSource(99))})
	if err != nil || dec.After.Held != [4]uint32{} || dec.Rewards != after.Held || len(loot) != 4 {
		t.Fatal(dec, loot, err)
	}
}

func TestOrderOmenActualBoosterRewards(t *testing.T) {
	g := Gameplay{}
	b, err := loadNativeBoost(&g)
	if err != nil {
		t.Fatal(err)
	}
	l := OrderLoot{native: b}
	if l.OmenCoupon(10362432) {
		t.Fatal("ordinary material treated as coupon")
	}
	count := 0
	for _, r := range b.Tables[endkeeperDungeonID].Coupons {
		for _, c := range r.Pool {
			id := uint32(c.Item)
			count++
			for seed := int64(0); seed < 50; seed++ {
				loot, err := l.RollOmenCoupon(id, boostTestRand{rand.New(rand.NewSource(seed))})
				if err != nil || len(loot) == 0 {
					t.Fatal(id, seed, loot, err)
				}
				for _, v := range loot {
					if _, ok := g.Items[v.Item]; !ok {
						t.Fatal(v)
					}
				}
			}
		}
	}
	if count != 9 {
		t.Fatal(count)
	}
}
