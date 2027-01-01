package main

import (
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestAccountFame567ActualPVFAndRoles(t *testing.T) {
	source, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if source == "" || db == "" {
		t.Skip("actual matching PVF and checkpoint required")
	}
	a, e := pvf.OpenScriptCache(source)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	season, e := catalog.LoadSeasonFame567(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range []struct {
		level    byte
		xp, want uint32
	}{
		{114, 198645260, 0}, {115, 0, 2415}, {115, 4999, 2415}, {115, 5000, 2465}, {115, 27313999, 6075}, {115, 198645260, 6075},
	} {
		if v := season.Fame(x.level, x.xp); v != x.want {
			t.Fatalf("season %+v: %d", x, v)
		}
	}
	data, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "roles.sqlite")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenEmblems567(t.Context()); e != nil {
		t.Fatal(e)
	}
	old := additionalAccountFame567
	defer func() { additionalAccountFame567 = old }()
	if e = installAdditionalAccountFame567(store, &season, gear, tickets); e != nil {
		t.Fatal(e)
	}
	roles, e := store.List(t.Context())
	if e != nil || len(roles) != 71 {
		t.Fatal(len(roles), e)
	}
	var stars, seasonSum uint64
	for _, role := range roles {
		missing, e := additionalAccountFame567.refreshStar(role.ID)
		if e != nil || len(missing) != 0 {
			t.Fatalf("role %d missing star definitions %v %v", role.ID, missing, e)
		}
		s, f := additionalAccountFame567.contributions(role.ID, role.Level)
		stars += uint64(s)
		seasonSum += uint64(f)
		if role.ID == 1 {
			if s != 0 || f != 6075 {
				t.Fatalf("actual Demo star=%d season=%d", s, f)
			}
			t.Logf("current actual Demo star=%d season=%d; XP=%d", s, f, additionalAccountFame567.xp.Load())
		}
	}
	t.Logf("71 actual roles: total stars %d season %d, remaining genuine account callbacks independently maintained", stars, seasonSum)
}
