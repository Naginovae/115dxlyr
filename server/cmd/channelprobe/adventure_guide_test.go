package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/quest"
)

// Replay the two different choices seen on 214 in separate login sessions.
// Only the C34s must change progress, and only on a temporary database.
func TestAdventureGuideCNCheckpoint(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_ARMORY_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("set pre-armory 214 checkpoint and CN data directory")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(save)
	check(err)
	path := filepath.Join(t.TempDir(), "guide.sqlite")
	check(os.WriteFile(path, raw, 0600))
	c, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	src := c.Source.Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(err)
	gp, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(err)
	ctx := t.Context()
	open := func() *quest.Session {
		store, err := characters.Open(path)
		check(err)
		roles, err := store.List(ctx)
		check(err)
		index := slices.IndexFunc(roles, func(r characters.Role) bool { return r.Name == "214" && r.Level == 115 })
		if index < 0 {
			t.Fatal("missing level 115 character 214")
		}
		return &quest.Session{Store: store, Role: roles[index], Starter: &starter, Gameplay: &gp, Catalog: &c}
	}
	s := open()
	defer func() { s.Store.Close() }()
	role := s.Role.ID
	before, err := s.Store.Quests(ctx, role, src)
	check(err)
	other, err := s.Store.Quests(ctx, 1, src)
	check(err)
	xp, err := s.Store.TotalExperience(ctx, role)
	check(err)
	gold, err := s.Store.Gold(ctx, role)
	check(err)
	bag, err := s.Store.Items(ctx, role)
	check(err)
	// The right-hand route issued a C1422 despite having no earlier
	// main-story quests left. Its confirmation must only resynchronize.
	var gate storySkipGate
	now := time.Now()
	reply, ids, err := gate.handle(now, s, true, 1422, make([]byte, 8))
	check(err)
	if !gate.empty || len(reply) != 1 || reply[0].ID != 1422 || len(ids) != 0 {
		t.Fatal("expected empty preview")
	}
	reply, ids, err = gate.handle(now.Add(time.Second), s, true, 2279, nil)
	check(err)
	if len(reply) != 3 || len(ids) != 0 || reply[0].ID != 342 || reply[1].ID != 291 || reply[2].ID != 21 ||
		!bytes.Equal(reply[0].Body, gamewire.CompletedQuests(before)) || !bytes.Equal(reply[1].Body, gamewire.QuestTriggers(before)) {
		t.Fatal("empty story confirmation changed progress")
	}
	if _, _, err = gate.handle(now.Add(2*time.Second), s, true, 2279, nil); err == nil {
		t.Fatal("unarmed confirmation accepted")
	}
	markers := []uint16{22861, 22930, 22863, 22934, 22892, 22935, 23047, 22954, 23009, 23126, 23046, 23106, 23154, 23107, 23132, 23155}
	for range 2 {
		for _, id := range markers {
			b := []byte{34, 0, 0, 0, 255, 255, 1, 0, 255, 255, 0, 0, 0, 0, 0, 0}
			binary.LittleEndian.PutUint16(b[2:], id)
			reply, err = s.Handle(34, b)
			check(err)
			if len(reply) != 3 || reply[0].ID != 34 || reply[1].ID != 342 || reply[2].ID != 21 {
				t.Fatal("unexpected reply", id)
			}
		}
		s.Store.Close()
		s = open()
	}
	after, err := s.Store.Quests(ctx, role, src)
	check(err)
	if len(after) != len(before)+len(markers) || !bytes.Equal(reply[1].Body, gamewire.CompletedQuests(after)) {
		t.Fatal("completion list changed on relog")
	}
	available := s.Available(after)
	for _, id := range markers {
		if !slices.Contains(after, characters.QuestState{ID: id, Status: "completed"}) || slices.Contains(available, uint32(id)) {
			t.Fatal("marker not persisted", id)
		}
	}
	for _, q := range before {
		if !slices.Contains(after, q) {
			t.Fatal("unrelated quest changed", q)
		}
	}
	if got, err := s.Store.Quests(ctx, 1, src); err != nil || !reflect.DeepEqual(got, other) {
		t.Fatal("other character changed", err)
	}
	if got, err := s.Store.TotalExperience(ctx, role); err != nil || got != xp {
		t.Fatal("experience changed", err)
	}
	if got, err := s.Store.Gold(ctx, role); err != nil || got != gold {
		t.Fatal("gold changed", err)
	}
	if got, err := s.Store.Items(ctx, role); err != nil || !reflect.DeepEqual(got, bag) {
		t.Fatal("inventory changed", err)
	}
}
