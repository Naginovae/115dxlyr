package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestDestiny3EightEffects567(t *testing.T) {
	p := os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if p == "" {
		t.Skip("requires exact III event")
	}
	a, e := pvf.OpenInspectionCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportDestiny3Rewards(a)
	if e != nil {
		t.Fatal(e)
	}
	ranks := [8]uint32{5, 2, 3, 5, 5, 5, 5, 3}
	effects, e := r.Effects567(ranks, [3]uint32{400311071, 400311072, 400311081})
	if e != nil || effects.InitialOracle != 600 || effects.ExtraLives != 3 || effects.FreeRefresh != 3 || effects.EscapeCooldownReduction != 50 || effects.RoomRecovery != 10 || effects.CombatPercent != 30 || effects.SpeedPercent != 30 || effects.AbyssIncursionLimitBonus != 3 || effects.RingDoubleChance != 80 || effects.RingHalfChance != 20 {
		t.Fatal(effects, e)
	}
	other, e := r.Effects567([8]uint32{}, [3]uint32{400311070, 400311077})
	if e != nil || other.AxeHPReduction != 70 || other.AxeShieldPercent != 70 || other.RandomBlesses != 1 {
		t.Fatal(other, e)
	}
	ranks[0] = 6
	if _, e = r.Effects567(ranks, [3]uint32{}); e == nil {
		t.Fatal("rank capped")
	}
	ranks[0] = 0
	if _, e = r.Effects567(ranks, [3]uint32{400311032}); e == nil {
		t.Fatal("legacy II relic accepted")
	}
	if _, e = r.Effects567(ranks, [3]uint32{400311071, 400311071}); e == nil {
		t.Fatal("duplicate relic")
	}
}
