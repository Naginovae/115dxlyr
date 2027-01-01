package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/world"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestSelectorReturnTownMove567(t *testing.T) {
	// Actual stage49: C35 after dungeon return leaves pending=true; a valid
	// C36 move succeeds, but N23 resets activation. The next C2077 must not
	// be blocked by the old selector even if the next C35 doesn't arrive.
	pending := true
	if !completeSelectorReturnOnTownMove567(&pending, true, true, true, true) || pending {
		t.Fatal("successful town move did not finalize stale return")
	}
	if !artifactReturnReady567(pending, false, false, false, false) {
		t.Fatal("town services incorrectly blocked after move")
	}
	if completeSelectorReturnOnTownMove567(&pending, true, true, true, true) {
		t.Fatal("finalized twice")
	}
	for i := 0; i < 4; i++ {
		p := true
		v := [4]bool{true, true, true, true}
		v[i] = false
		if completeSelectorReturnOnTownMove567(&p, v[0], v[1], v[2], v[3]) || !p {
			t.Fatalf("unsafe/failed move cleared pending %d", i)
		}
	}
	if completeSelectorReturnOnTownMove567(nil, true, true, true, true) {
		t.Fatal("nil pending accepted")
	}
}

// Replay the real C36 from The Last Sanctuary into Seria after the
// confirmed C35. The genuine world handler must acknowledge the move.
func TestSelectorReturnTownMove567Actual(t *testing.T) {
	dir, save := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if dir == "" || save == "" {
		t.Skip("requires matching catalog and isolated save")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	wc, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(e)
	data, e := os.ReadFile(save)
	check(e)
	path := filepath.Join(t.TempDir(), "world.sqlite")
	check(os.WriteFile(path, data, 0600))
	store, e := characters.Open(path)
	check(e)
	defer store.Close()
	check(store.OpenWorld(t.Context()))
	roles, e := store.List(t.Context())
	check(e)
	var role characters.Role
	for _, r := range roles {
		if r.ID == 1 {
			role = r
			break
		}
	}
	if role.ID == 0 {
		t.Fatal("role missing")
	}
	origin := characters.Position{Town: 241, Area: 0, X: 102, Y: 220}
	session := &world.Session{Catalog: &wc, Store: store, Role: role, Position: origin}
	raw, e := hex.DecodeString("26000000010000002002370105f1000000000000000000000000000000000000")
	check(e)
	pp, e := handleEventTown(false, nil, session, 36, raw)
	check(e)
	accepted := false
	for _, p := range pp {
		accepted = accepted || (p.Kind == 1 && p.ID == 36 && len(p.Body) == 1 && p.Body[0] == 1 && p.Name == "town_change_ack")
	}
	if !accepted || session.Position.Town != 38 || session.Position.Area != 1 {
		t.Fatalf("real Seria move not accepted: %+v", session.Position)
	}
	pending := true
	if !completeSelectorReturnOnTownMove567(&pending, true, true, true, accepted) || !artifactReturnReady567(pending, false, false, false, false) {
		t.Fatal("real return remains stranded")
	}
}
