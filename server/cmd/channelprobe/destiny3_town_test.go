package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestDestiny3EventsCoexist(t *testing.T) {
	ids := roadTownEvents(new(catalog.PrimevalRoad), []uint16{689})
	if slices.Contains(destiny3TownEvents(false, ids), 4171) {
		t.Fatal("unexpected activation")
	}
	active := destiny3TownEvents(true, destiny3TownEvents(true, ids))
	if !slices.Equal(active, []uint16{689, 2797, 4171}) || !slices.Equal(ids, []uint16{689, 2797}) {
		t.Fatal(active, ids)
	}
	if _, err := gamewire.ActiveEvents565(active); err != nil {
		t.Fatal(err)
	}
}

func TestDestiny3Transfer(t *testing.T) {
	testDestiny3Transfer(t, false)
}

func TestDestiny3Transfer567(t *testing.T) {
	testDestiny3Transfer(t, true)
}

func testDestiny3Transfer(t *testing.T, cn567 bool) {
	dir, cache := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if dir == "" || cache == "" {
		t.Skip("CN 56.5.15 event data required")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	w, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(err)
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	store, err := characters.Open(":memory:")
	check(err)
	defer store.Close()
	ctx := t.Context()
	check(store.OpenWorld(ctx))
	var dungeon catalog.Dungeon
	if cn567 {
		dir567 := os.Getenv("DNF_TEST_567_BASE")
		if dir567 == "" {
			t.Skip("requires the restored CN 56.7 test copy")
		}
		road, err := pvf.OpenInspectionCache(filepath.Join(dir, "primeval-56515.db"))
		check(err)
		defer road.Close()
		check(installRoadTown(road, &w, &q))
		base, err := pvf.OpenInspectionCache(filepath.Join(dir567, "events-56715.db"))
		check(err)
		defer base.Close()
		check(catalog.ApplyQuests567(&q, base))
		if !q.HiddenQuest567(catalog.Destiny3Intro) || installDestiny3Town(cache, &w, &q, store, &dungeon, true) == nil {
			t.Fatal("old client cache accepted by 56.7.15")
		}
		cache = filepath.Join(dir567, "destiny3-56715.db")
	}
	check(installDestiny3Town(cache, &w, &q, store, &dungeon, cn567))
	for id := uint32(catalog.Destiny3Intro); id <= catalog.Destiny3Clear; id++ {
		if q.HiddenQuest567(id) || !q.Quests[id].Destiny3Active() {
			t.Fatal("missing restored quest", id)
		}
	}
	if cn567 && (!q.HiddenQuest567(26579) || !q.Quests[catalog.PrimevalRoadMaterialQuest].RoadSeeking567()) {
		t.Fatal("unrelated 56.7 quest state changed")
	}
	role, err := store.Create(ctx, "TownTrial", 0, make([]byte, 12))
	check(err)
	origin := characters.Position{Town: 38, Area: 1, X: 561, Y: 234, Return: &characters.Position{Town: 241, Area: 0, X: 383, Y: 207}}
	check(store.SavePosition(ctx, role.ID, w.Source.Checksum, origin))
	s := &world.Session{Catalog: &w, Store: store, Role: role, Position: origin}
	check(s.Validate(characters.Position{Town: 38, Area: 1, X: 220, Y: 250}))
	move := func(town, area, from uint32) error {
		b := make([]byte, 32)
		binary.LittleEndian.PutUint32(b, town)
		binary.LittleEndian.PutUint32(b[4:], area)
		binary.LittleEndian.PutUint32(b[13:], from)
		binary.LittleEndian.PutUint16(b[17:], uint16(s.Position.Area))
		b[12], b[24] = 5, 5
		packets, err := handleEventTown(true, nil, s, 36, b)
		if err == nil && (len(packets) != 3 || packets[0].ID != 36 || packets[1].ID != 23 || packets[2].ID != 24) {
			t.Fatal(packets)
		}
		return err
	}
	s.Role.Level = 114
	if move(261, 0, 38) == nil {
		t.Fatal("level restriction")
	}
	s.Role.Level = 115
	if move(261, 0, 39) == nil || move(261, 1, 38) == nil {
		t.Fatal("bad arrival accepted")
	}
	check(move(261, 0, 38))
	if s.Position.X != 672 || s.Position.Y != 357 || s.Position.Town != 261 || s.Transient {
		t.Fatal(s.Position)
	}
	if _, _, err = enterDestiny3(dungeon, s.Role, s, []byte{0}); err == nil {
		t.Fatal("accepted malformed C1944")
	}
	bad := dungeon
	bad.ID = catalog.DestinyDungeonID
	if _, _, err = enterDestiny3(bad, s.Role, s, nil); err == nil {
		t.Fatal("accepted a legacy event")
	}
	s.Role.FatigueUsed, s.Role.Fatigue = 156, 156
	scene, packets, err := enterDestiny3(dungeon, s.Role, s, nil)
	check(err)
	if len(packets) != 7 || !inDestiny3(scene, s.Role.ID) || scene.FatigueUsed != 156 || scene.Room.ID != 400007730 {
		t.Fatal("invalid entry scene")
	}
	for i, id := range []uint16{23, 26, 27, 3, 16, 28, 29} {
		if packets[i].ID != id {
			t.Fatal("wrong town transition", packets[i].ID)
		}
	}
	if ok, _ := dungeon.Revival(scene.Room); ok {
		t.Fatal("revival allowed")
	}
	_, err = scene.Handle(37, make([]byte, 16))
	check(err)
	if !scene.Loaded || scene.Completed {
		t.Fatal("incorrect phase state")
	}
	back, err := normalReturnPackets(scene, s)
	check(err)
	if len(back) == 0 || s.Position.Town != 261 || s.Position.Return == nil || s.Position.Return.Town != 38 {
		t.Fatal("missing event town anchor")
	}
	if move(269, 0, 261) == nil {
		t.Fatal("cross-event jump")
	}
	b := make([]byte, 7)
	binary.LittleEndian.PutUint16(b, 673)
	binary.LittleEndian.PutUint16(b[2:], 357)
	_, err = handleEventTown(true, nil, s, 35, b)
	check(err)
	saved, err := store.LoadPosition(ctx, role.ID, w.Source.Checksum, characters.Position{})
	check(err)
	if !reflect.DeepEqual(saved, origin) {
		t.Fatal("transient location persisted", saved)
	}
	check(move(38, 1, 261))
	if _, _, err = enterDestiny3(dungeon, s.Role, s, nil); err == nil {
		t.Fatal("entered from Seria")
	}
	if !reflect.DeepEqual(s.Position, origin) {
		t.Fatal("lost Seria return")
	}
	check(move(261, 0, 38))
	_, err = previousEventTown(true, nil, s, nil)
	check(err)
	if !reflect.DeepEqual(s.Position, origin) {
		t.Fatal("lost previous town")
	}
}
