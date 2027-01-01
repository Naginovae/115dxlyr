package main

import (
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

const delilahCapture567 = "00ffffe8030000090d00100009000a000b0011000c000e000f00000000000000"

func TestDelilahDisjointGate567(t *testing.T) {
	raw, e := hex.DecodeString(delilahCapture567)
	if e != nil {
		t.Fatal(e)
	}
	req, e := gamewire.DecodeDisjointRequest(raw)
	if e != nil || req.Context != 1000 || len(req.SourceSlots) != 9 {
		t.Fatal(req, e)
	}
	base := tutorial.Session{Role: 1, Active: true, Loaded: true, Completed: true, Normal: true}
	if !delilahDisjointAllowed567(&base, 1, req) {
		t.Fatal("genuine cleared room NPC rejected")
	}
	for _, change := range []func(*tutorial.Session){
		func(s *tutorial.Session) { s.Completed = false }, func(s *tutorial.Session) { s.Loaded = false }, func(s *tutorial.Session) { s.Active = false }, func(s *tutorial.Session) { s.Normal = false }, func(s *tutorial.Session) { s.Training = true }, func(s *tutorial.Session) { s.Raid = true }, func(s *tutorial.Session) { s.Odyssey = true }, func(s *tutorial.Session) { s.CinematicOnly = true },
	} {
		x := base
		change(&x)
		if delilahDisjointAllowed567(&x, 1, req) {
			t.Fatal("unverified dungeon scene accepted")
		}
	}
	if delilahDisjointAllowed567(&base, 2, req) {
		t.Fatal("other role accepted")
	}
	wrong := req
	wrong.Context = 400001692
	if delilahDisjointAllowed567(&base, 1, wrong) {
		t.Fatal("non-Delilah disjoint accepted")
	}
}

func TestDelilahDisjointActualStage51(t *testing.T) {
	save := os.Getenv("DNF_TEST_DELILAH_SAVE")
	if save == "" {
		t.Skip("requires actual isolated capture")
	}
	m := testCNMachine(t)
	if !m.armory.allows(1000) {
		t.Fatal("actual PVF NPC1000 not authorized")
	}
	data, e := os.ReadFile(save)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "delilah.sqlite")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	raw, e := hex.DecodeString(delilahCapture567)
	if e != nil {
		t.Fatal(e)
	}
	req, e := gamewire.DecodeDisjointRequest(raw)
	if e != nil {
		t.Fatal(e)
	}
	before, e := store.Items(t.Context(), 1)
	if e != nil {
		t.Fatal(e)
	}
	ids := map[int64]bool{}
	for _, slot := range req.SourceSlots {
		for _, i := range before {
			if i.Space == 0 && i.Slot == slot && i.ID > 0 {
				ids[i.ID] = true
				break
			}
		}
	}
	if len(ids) != 9 {
		t.Fatalf("actual capture lacks nine source items %v", ids)
	}
	rows, replay, e := m.exchange(t.Context(), store, 1, "stage51-delilah-9", raw)
	if e != nil || replay || len(rows) == 0 {
		t.Fatal(e, replay, len(rows))
	}
	after, e := store.Items(t.Context(), 1)
	if e != nil {
		t.Fatal(e)
	}
	for _, i := range after {
		if ids[i.ID] {
			t.Fatalf("consumed source instance %d remains", i.ID)
		}
	}
	rows2, replay, e := m.exchange(t.Context(), store, 1, "stage51-delilah-9", raw)
	if e != nil || !replay || len(rows2) != len(rows) {
		t.Fatal("native replay not idempotent", e)
	}
	pp, e := m.refresh(t.Context(), store, 1, req, rows)
	if e != nil || len(pp) != 3 {
		t.Fatal(e, pp)
	}
	t.Logf("actual nine owned equipment sources, %d materials, native C26 reply and inventory refresh", len(rows))
}
