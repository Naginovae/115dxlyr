package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"os"
	"path/filepath"
	"testing"
)

func TestAICompanionRealSource567(t *testing.T) {
	path := os.Getenv("DNF_TEST_AI_COPY")
	dir := os.Getenv("DNF_TEST_567_BASE")
	if path == "" || dir == "" {
		t.Skip("isolated copy and current catalog required")
	}
	const src = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	if e != nil {
		t.Fatal(e)
	}
	starter, e = starter.WithSkillRules567()
	if e != nil {
		t.Fatal(e)
	}
	hotbar, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	if e != nil {
		t.Fatal(e)
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	lookup, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	old := itemByTemplate
	itemByTemplate = lookup.Item
	defer func() { itemByTemplate = old }()
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.EnableSkillEnhancement567()
	roles, e := s.List(t.Context())
	if e != nil || len(roles) < 3 {
		t.Fatal(e)
	}
	owner := roles[0]
	ok := 0
	bad := map[string]int{}
	for _, r := range roles[1:] {
		_, e = s.AICompanionSelection567(t.Context(), owner.ID, []int32{int32(r.Slot)})
		if e != nil {
			t.Fatal(e)
		}
		b, e := aiTag567(s, owner, starter, hotbar)
		if e != nil {
			bad[e.Error()]++
			continue
		}
		if len(b) < 100 || b[3] != 1 {
			t.Fatal("missing full role")
		}
		ok++
	}
	t.Logf("source compatible companions=%d/%d; rejected=%v", ok, len(roles)-1, bad)
	if ok == 0 {
		t.Fatal("no current role encoded")
	}
	var state aiCompanion567
	scene := &tutorial.Session{Role: owner.ID, Active: true, Normal: true, Run: "fixture"}
	for _, r := range roles[1:] {
		s.AICompanionSelection567(t.Context(), owner.ID, []int32{int32(r.Slot)})
		state.freeze(s, owner, scene, starter, hotbar)
		if state.err == nil {
			break
		}
		state = aiCompanion567{}
	}
	if state.body == nil {
		t.Fatal("freeze")
	}
	s.AICompanionSelection567(t.Context(), owner.ID, []int32{})
	f, e := state.snapshot(s, owner, scene, starter, hotbar)
	if e != nil || f[3] != 1 {
		t.Fatal("selection changed frozen run")
	}
	scene.Active = false
	f, e = state.snapshot(s, owner, scene, starter, hotbar)
	if e != nil || f[3] != 0 {
		t.Fatal("town retained stale roster")
	}
}
