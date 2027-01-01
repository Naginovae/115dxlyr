package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestProficiency567DefaultDisabled(t *testing.T) {
	if _, enabled, err := proficiencyEnabled567(proficiencyDefault567, "56.7.15.0", nil); err != nil || enabled {
		t.Fatal("candidate unexpectedly enabled")
	}
	for _, q := range []struct{ o, b string }{{"true", "56.0.21.0"}, {"true", "56.7.15.0"}, {"bad", "56.7.15.0"}} {
		if _, enabled, err := proficiencyEnabled567(q.o, q.b, nil); err == nil || enabled {
			t.Fatal("invalid opt-in accepted")
		}
	}
}

func TestProficiency567ActualPVFHandler(t *testing.T) {
	cache, dir := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if cache == "" || dir == "" {
		t.Skip("set matching PVF and catalog directory")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(cache)
	check(err)
	defer a.Close()
	if _, enabled, err := proficiencyEnabled567(proficiencyDefault567, "56.7.15.0", a); err != nil || enabled {
		t.Fatal("actual PVF enabled candidate without permission")
	}
	rules, enabled, err := proficiencyEnabled567("true", "56.7.15.0", a)
	check(err)
	if !enabled {
		t.Fatal("actual exact-version opt-in rejected")
	}
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	gp, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), a.Snapshot().Checksum)
	check(err)
	s, err := characters.Open(filepath.Join(t.TempDir(), "honor-test.sqlite"))
	check(err)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	r, err := s.Create(ctx, "HonorFixture", 0, make([]byte, 12))
	check(err)
	const template = 10327268
	row, err := s.GrantBagItem(ctx, r.ID, "proficiency-test", template, 2, 0, "[etc]")
	check(err)
	body := make([]byte, 16)
	binary.LittleEndian.PutUint16(body, row.Slot)
	body[2] = 2
	resolve := proficiencyCapsuleLookup567(tickets)
	// No commit in dungeon or when reserved bytes are set.
	if _, handled, err := handleProficiency567(s, r, "fixture", 1, body, false, rules, gp, resolve); !handled || err == nil {
		t.Fatal("dungeon request accepted")
	}
	body[15] = 1
	if _, handled, err := handleProficiency567(s, r, "fixture", 1, body, true, rules, gp, resolve); !handled || err == nil {
		t.Fatal("malformed request accepted")
	}
	body[15] = 0
	if _, handled, _ := handleProficiency567(s, r, "fixture", 1, body[:8], true, rules, gp, resolve); handled {
		t.Fatal("unrelated request intercepted")
	}
	packets, handled, err := handleProficiency567(s, r, "fixture", 1, body, true, rules, gp, resolve)
	check(err)
	if !handled || len(packets) != 3 || packets[0].ID != 30 || packets[1].ID != 37 || packets[2].ID != 14 || packets[0].Body[0] != 1 || packets[0].Body[3] != 0x1a {
		t.Fatalf("invalid success response %+v", packets)
	}
	state, err := s.Proficiency567(ctx, r.ID, rules)
	check(err)
	want, err := rules.Apply(catalog.ProficiencyState567{Level: 1}, 100000000)
	check(err)
	if state != want {
		t.Fatalf("actual 2x50m progression %+v want %+v", state, want)
	}
	current, err := gamewire.WithProficiencyExperience567(packets[1].Body, state, rules)
	check(err)
	if binary.LittleEndian.Uint32(current[58:62]) != state.Level || binary.LittleEndian.Uint64(current[62:70]) != state.Experience {
		t.Fatal("proficiency projection missing")
	}
	if binary.LittleEndian.Uint32(packets[2].Body[5:9]) != ^uint32(0) {
		t.Fatal("last consumed slot not cleared")
	}
	replay, handled, err := handleProficiency567(s, r, "fixture", 1, body, true, rules, gp, resolve)
	check(err)
	if !handled || len(replay) != 3 || !bytes.Equal(replay[0].Body, packets[0].Body) {
		t.Fatal("replay ACK differs")
	}
	actual, err := s.Proficiency567(ctx, r.ID, rules)
	check(err)
	if actual != want {
		t.Fatal("replay double granted proficiency")
	}
	t.Logf("real PVF C30 candidate: two 50m capsules, honor %d with remainder %d; inventory cleared, replay unchanged", state.Level, state.Experience)
}
