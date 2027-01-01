package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestCurrentFatiguePotionResolver567(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires current 56.7 scripts")
	}
	a, e := pvf.OpenInspectionCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	resolve := NewFatiguePotionResolver(a)
	for i := 0; i < 2; i++ {
		p, ok := resolve(10000541)
		if !ok || p.Amount != 30 || p.DailyUses != 1 || p.CooldownMS != 10000 || !p.Village || !p.Dungeon {
			t.Fatalf("current sourced potion %+v", p)
		}
	}
	p, ok := resolve(490705641)
	if !ok || p.Amount != 156 || p.MinimumLevel != 96 || p.CooldownMS != 1000 || p.DailyUses != 1 || !p.AssaultRestricted {
		t.Fatalf("current 156-dose potion %+v", p)
	}
	if _, ok := resolve(1); ok {
		t.Fatal("ordinary coin falsely admitted")
	}
	if _, ok := resolve(490044731); ok {
		t.Fatal("primary archive unexpectedly invented omitted event item")
	}
}
