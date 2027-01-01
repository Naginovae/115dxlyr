package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func TestTrainingRoomSelection(t *testing.T) {
	d := catalog.Dungeon{ID: 5000, TrainingRoom: true, NoFatigue: true, NoExperience: true,
		MinimumLevel: 1, Rooms: []catalog.Room{{ID: 36250}}}
	checkTrainingRoom(t, d)
	d.TrainingRoom = false
	s, err := tutorial.NewQuestDungeon(d, 1)
	if err != nil {
		t.Fatal(err)
	}
	req := make([]byte, 32)
	binary.LittleEndian.PutUint32(req, d.ID)
	req[8], req[9], req[10] = 1, 255, 255
	if _, err := s.Handle(16, req); err == nil || s.Active || freeSkillMaterials(s) {
		t.Fatal("practice bit enabled training rules for an ordinary dungeon")
	}
}

func TestTrainingRoomCatalog(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR for Pungjin scripts")
	}
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		cache = filepath.Join(dir, "scripts.db")
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ds, err := catalog.ImportTrainingRooms(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 5 || ds[100003314].ID != 0 {
		t.Fatalf("unexpected public training rooms: %d", len(ds))
	}
	for _, id := range []uint32{5000, 100003651, 100003652, 100003653, 100003654} {
		d := ds[id]
		if d.ID != id || !d.TrainingRoom || !d.NoFatigue || !d.NoExperience || !d.ExcludeGoldDrop || d.MinimumLevel != 1 {
			t.Fatalf("training rules missing for %d", id)
		}
		checkTrainingRoom(t, d)
	}
}

func checkTrainingRoom(t *testing.T, d catalog.Dungeon) {
	t.Helper()
	store, role := soloStore(t)
	pos := characters.Position{Town: 2, Area: 3, X: 275, Y: 248}
	town := &world.Session{Store: store, Role: role, Position: pos}
	var g trainingGate
	req := make([]byte, 32)
	binary.LittleEndian.PutUint32(req, d.ID)
	req[8], req[9], req[10] = 1, 255, 255
	if _, _, err := g.enter(town, req); err == nil {
		t.Fatal("C16 accepted without C15")
	}
	town.Transient = true
	if _, err := g.open(town, d, req[:8]); err == nil {
		t.Fatal("training in a transient raid room")
	}
	town.Transient = false
	p, err := g.open(town, d, req[:8])
	if err != nil || len(p) != 5 || p[0].ID != 15 || p[1].ID != 23 || p[2].ID != 26 || p[3].ID != 27 ||
		len(p[3].Body) != 45 || p[3].Body[21] != 1 || p[4].ID != 3 {
		t.Fatal("C15 preparation", p, err)
	}
	relogin := *town
	if _, _, err := g.enter(&relogin, req); err == nil {
		t.Fatal("stale training gate")
	}
	for _, off := range []int{0, 4, 7, 8, 9, 16, 31} {
		bad := bytes.Clone(req)
		bad[off] ^= 1
		if _, _, err := g.enter(town, bad); err == nil {
			t.Fatalf("unexpected C16 option at %d", off)
		}
	}
	s, p, err := g.enter(town, req)
	if err != nil || g.owns(town) || len(p) != 3 || p[0].ID != 16 || p[1].ID != 28 || p[2].ID != 29 ||
		p[1].Body[12] != 1 || p[1].Body[16] != 1 || p[1].Body[8] != d.Start[0] ||
		binary.LittleEndian.Uint32(p[2].Body[32:]) != s.Room.ID || p[2].Body[36] != 0 {
		t.Fatal("C16 training entry", p, err)
	}
	load := func() {
		if p, err := s.Handle(37, make([]byte, 16)); err != nil || !s.Loaded || len(p) != 3 || p[2].ID != 30 {
			t.Fatal("C37 training load", p, err)
		}
	}
	load()
	target := make([]byte, 128)
	target[0] = 3
	if _, err := s.Handle(45, target); err == nil || !s.Loaded {
		t.Fatal("warp to missing cell")
	}
	if d.ID != 5000 {
		for _, x := range []byte{0, 2, 1} {
			target[0] = x
			p, err := s.Handle(45, target)
			if err != nil || len(p) != 1 || p[0].ID != 29 || s.Room.ID != 100010442+uint32(x) || s.Loaded {
				t.Fatal("training warp", x, p, err)
			}
			load()
		}
	}
	var u skillMaterialUse
	if _, _, err := u.apply(s, role.ID, 10, characters.DiscardRequest{Space: 0, Slot: 122, Template: 3037, Reason: 2, Count: 3}); err != nil {
		t.Fatal("cube charge in training", err)
	}
	for _, op := range []uint16{39, 46, 69, 70, 71, 72} {
		if p, err := s.Handle(op, make([]byte, 64)); err != nil || len(p) != 0 || s.Completed || s.ResultPackets != nil {
			t.Fatal("training settlement", op, p, err)
		}
	}
	if s.FatigueUsed != role.FatigueUsed {
		t.Fatal("charged fatigue for practice")
	}
	back, err := normalReturnPackets(s, town)
	if err != nil || len(back) < 4 || back[1].ID != 42 || !bytes.Equal(back[2].Body, town.Placement()[0].Body) || s.Active || town.Position != pos {
		t.Fatal("return from training", back, err)
	}
}
