package catalog

import (
	"dnflocal/internal/pvf"
	"math/rand"
	"os"
	"testing"
)

func TestAsrahanPrePlanActual567(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		t.Skip("current PVF")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportAsrahanPreRule567(a)
	if e != nil {
		t.Fatal(e)
	}
	for mode := byte(0); mode <= 1; mode++ {
		p, e := r.Plan(mode, "2026-12-31", 1234)
		if e != nil {
			t.Fatal(e)
		}
		rng := rand.New(rand.NewSource(10))
		loot, e := RollRaidRewards(r.Rewards[mode], func(n uint64) uint64 { return uint64(rng.Int63n(int64(n))) })
		if e != nil || len(loot) == 0 {
			t.Fatalf("actual rewards %v %v", loot, e)
		}
		t.Logf("mode %d, authored map cells %d, 5 paired bosses %+v, source reward roots %d, actual draw %+v", mode, len(r.Cells), p.Encounters, len(r.Rewards[mode]), loot)
	}
}
