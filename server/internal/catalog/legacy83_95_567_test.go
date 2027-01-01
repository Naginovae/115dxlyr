package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestLegacy83_95Actual567(t *testing.T) {
	f := os.Getenv("DNF_TEST_LEGACY83_95_CACHE")
	if f == "" {
		t.Skip("actual current source required")
	}
	a, e := pvf.OpenScriptCache(f)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := LoadLegacy83_95Rules567(a)
	if e != nil {
		t.Fatal(e)
	}
	tw, bd := r[83], r[95]
	t.Logf("totalwar maps=%d grid=%d roots=%d; borderline maps=%d routes=%d roots=%d", len(tw.Rooms), len(tw.Grid), len(tw.RewardRoots), len(bd.Rooms), len(bd.Routes), len(bd.RewardRoots))
	if len(tw.Rooms) != 36 || len(tw.FinalTargets) != 3 || tw.Result != 100007904 || len(bd.Rooms) != 12 || len(bd.Routes) != 6 || bd.WeeklyRewards != 1 || len(bd.Memory) != 9 {
		t.Fatal("actual route shape mismatch")
	}
}
