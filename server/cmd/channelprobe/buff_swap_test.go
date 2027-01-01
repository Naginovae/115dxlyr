package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestBuffSwapRealRolePolicy(t *testing.T) {
	path, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_BUFF_DB")
	if path == "" || db == "" {
		t.Skip("isolated source and migration fixture required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := catalog.ImportBuffSwap(a)
	if e != nil {
		t.Fatal(e)
	}
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	starter, e := catalog.ImportStarter(a)
	if e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(db)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	roles, e := s.List(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	permissive := characters.BuffSwapPolicy{Skill: func(uint16) bool { return true }, Item: func(uint16, byte, characters.Item, byte, uint16) bool { return true }}
	count := 0
	for _, r := range roles {
		raw, e := s.BuffSwap(t.Context(), r.ID, permissive)
		if e != nil {
			t.Fatal(r.ID, e)
		}
		if raw.Skill == 0 && len(raw.Bindings) == 0 {
			continue
		}
		prof, e := starter.Profession(r.Profession)
		if e != nil {
			t.Fatal(e)
		}
		// Verify eligibility with a known learned effective tree, separately from
		// migration of skill points. Runtime uses the actual current page.
		tree := []gamewire.Skill{{ID: raw.Skill, Level: 1}}
		policy := makeBuffPolicy(r, prof, tree, c, eq.Item)
		if !policy.Skill(raw.Skill) {
			t.Fatal("source-incompatible saved skill", r.ID, raw.Skill, prof.Job, r.Growth)
		}
		inactive := makeBuffPolicy(r, prof, nil, c, eq.Item)
		if raw.Skill != 0 && inactive.Skill(raw.Skill) {
			t.Fatal("unlearned skill permitted")
		}
		state, e := s.BuffSwap(t.Context(), r.ID, policy)
		if e != nil || len(state.Bindings) != len(raw.Bindings) {
			t.Logf("role=%d source=%s growth=%d saved=%d projected=%d", r.ID, prof.Job, r.Growth, len(raw.Bindings), len(state.Bindings))
			for _, b := range raw.Bindings {
				d, ok := eq.Item(b.Item.Template)
				t.Logf("target=%d template=%d space=%d kind=%q exists=%v allowed=%v", b.Target, b.Item.Template, b.Item.Space, d.Kind, ok, policy.Item(raw.Skill, b.Target, b.Item, 255, 264))
			}
			t.Fatal("source-backed item rejected", e)
		}
		count += len(state.Bindings)
	}
	if count == 0 {
		t.Fatal("no migrated registrations")
	}
	t.Logf("%d real instance bindings source-validated", count)
}
