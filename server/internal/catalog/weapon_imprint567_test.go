package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestWeaponImprint567CurrentPVF(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rules, err := ImportWeaponImprints567(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 5 {
		t.Fatalf("imprint types %d", len(rules))
	}
	for id, r := range rules {
		if id != r.Ticket || len(r.WeaponIDs) == 0 || r.CooldownMS != 86400000 {
			t.Fatalf("invalid authored imprint %d", id)
		}
		t.Logf("imprint %d eligible explicit templates %d", id, len(r.WeaponIDs))
	}
}
