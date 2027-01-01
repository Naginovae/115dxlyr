package catalog

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

type orderRolls []int64

func (r *orderRolls) NextInt(n int64) (int64, error) {
	if len(*r) == 0 {
		return 0, fmt.Errorf("unexpected draw of %d", n)
	}
	v := (*r)[0]
	*r = (*r)[1:]
	return v, nil
}

func TestOrderLootValidation(t *testing.T) {
	for _, pool := range []orderPool{nil, {{Item: 0, Weight: 1, Quantity: 1}}, {{Item: 1, Weight: 0, Quantity: 1}}, {{Item: 1, Weight: 1, Quantity: 0}}, {{Item: -1, Weight: 1, Quantity: 1}}} {
		if err := pool.validate(false); err == nil {
			t.Fatal("allowed invalid physical choice", pool)
		}
	}
	pool := orderPool{{Item: -1, Weight: 4, Quantity: 1}, {Item: 2, Weight: 7, Quantity: 1}}
	if err := pool.validate(true); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int64{-1, 11, 12} {
		if _, err := pool.pick(&orderRolls{n}); err == nil {
			t.Fatal("allowed invalid roll", n)
		}
	}
	if _, err := pool.pick(&orderRolls{}); err == nil {
		t.Fatal("ignored random source failure")
	}
	if (*OrderLoot)(nil).Supports(endkeeperDungeonID) {
		t.Fatal("uninitialized table enabled")
	}
}

func TestCNOrderLoot(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires the CN script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	d, err := ImportOrderDungeons(a)
	if err != nil {
		t.Fatal(err)
	}
	g := Gameplay{Source: a.Snapshot()}
	l, err := ImportOrderLoot(a, &g, os.Getenv("DNF_NATIVE_ABYSS_567") == "1")
	if err != nil {
		t.Fatal(err)
	}
	if a.Snapshot().Checksum == rewardBoost567Cache && (os.Getenv("DNF_NATIVE_ABYSS_567") == "1") != l.NativeOmen() {
		t.Fatal("current cache did not activate native rewards")
	}
	if (l.native == nil && len(g.Items) != 839) || len(l.source.Virtual) != 13 || len(l.source.Primer) != 50 || l.Supports(100005066) {
		t.Fatal("unexpected item count", len(g.Items))
	}
	for _, v := range d.Dungeons {
		if !l.Supports(v.ID) {
			t.Fatal(v.ID)
		}
		if _, err := l.Roll(v, nil); err != nil {
			t.Fatal(err)
		}
	}
	l.native = nil // The following deterministic fixtures exercise fallback only.
	for _, tc := range []struct {
		i     int
		draw  orderRolls
		grade int
		want  []OrdinaryReward
	}{
		{0, orderRolls{474499, 474499}, 40, []OrdinaryReward{{10362432, 2}}},
		{1, orderRolls{474500, 474500, 0}, 41, []OrdinaryReward{{10362432, 2}, {100401592, 1}, {101001149, 1}}},
		{0, orderRolls{999999, 999999, 359}, 45, []OrdinaryReward{{10362432, 2}, {100401643, 1}, {100323456, 1}}},
		{2, orderRolls{0, 0, 0, 59, 0, 0}, 43, []OrdinaryReward{{10362432, 12}, {100401597, 1}, {101001151, 1}, {101001151, 1}}},
		{2, orderRolls{0, 0, 0, 60, 2}, 43, []OrdinaryReward{{10362432, 12}, {100401597, 1}, {101001151, 1}, {10400396, 5}}},
		{3, orderRolls{0, 0, 0, 54, 0, 0}, 44, []OrdinaryReward{{10362432, 24}, {100401598, 1}, {101001152, 1}, {101001152, 1}}},
		{4, orderRolls{0, 0, 0, 55}, 44, []OrdinaryReward{{10362432, 24}, {100401598, 1}, {101001152, 1}, {10409489, 1}}},
		{5, orderRolls{0, 0, 0, 80, 5}, 45, []OrdinaryReward{{10362432, 24}, {100401598, 1}, {101001152, 1}, {10400396, 10}}},
	} {
		got, err := l.Roll(d.Dungeons[tc.i], &tc.draw)
		if err != nil || len(tc.draw) > 0 || got.PrimerGrade != tc.grade || !slices.Equal(got.Rewards, tc.want) {
			t.Fatalf("maze %d: got %+v, want %v: %v", tc.i, got, tc.want, err)
		}
		if tc.i < 2 {
			if got.Boss != 109019266 || got.AuxiliaryBoss != 109019280 || got.OathGrade != 40 {
				t.Fatal(got)
			}
		} else if got.Boss != 109008634 || got.AuxiliaryBoss != 0 || got.OathGrade != tc.grade {
			t.Fatal(got)
		}
	}
}

func TestCNExistingOmenCouponWithoutNativeNotices(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires actual CN cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	if a.Snapshot().Checksum != rewardBoost567Cache {
		t.Skip("different source")
	}
	g := Gameplay{Source: a.Snapshot()}
	l, err := ImportOrderLoot(a, &g, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if l.NativeOmen() || !l.OmenCoupon(10416150) || l.OmenCoupon(10362432) {
		t.Fatal("coupon availability or native flag wrong")
	}
	for id := range l.couponCatalog().couponLeafIDs() {
		if _, ok := g.Items[id]; !ok {
			t.Fatal("missing coupon leaf", id)
		}
	}
	loot, err := l.RollOmenCoupon(10416150, nil)
	if err != nil || len(loot) == 0 {
		t.Fatal(loot, err)
	}
	for _, r := range loot {
		if _, ok := g.Items[r.Item]; !ok {
			t.Fatal("unknown coupon reward", r)
		}
	}
	old, err := ImportOrderLoot(a, &Gameplay{Source: a.Snapshot()}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if old.OmenCoupon(10416150) {
		t.Fatal("old protocol profile unexpectedly enabled coupon")
	}
}
