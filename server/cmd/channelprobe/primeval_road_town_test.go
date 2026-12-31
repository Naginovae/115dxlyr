package main

import (
	"context"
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
	"dnflocal/internal/quest"
	"dnflocal/internal/world"
)

func TestPrimevalRoadTownEvents(t *testing.T) {
	base := []uint16{689}
	if !slices.Equal(roadTownEvents(nil, base), base) {
		t.Fatal("inactive event exposed")
	}
	road := new(catalog.PrimevalRoad)
	ids := roadTownEvents(road, roadTownEvents(road, base))
	if !slices.Equal(ids, []uint16{689, 2797}) {
		t.Fatalf("open events %v", ids)
	}
	if _, err := gamewire.ActiveEvents565(ids); err != nil {
		t.Fatal(err)
	}
}

func TestPrimevalRoadTownQuestFlow(t *testing.T) {
	name, base := os.Getenv("DNF_TEST_565_CACHE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if name == "" || base == "" {
		t.Skip("set DNF_TEST_565_CACHE and DNF_TEST_SCRIPT_CACHE for the town integration")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenInspectionCache(name)
	check(err)
	defer a.Close()
	primary, err := pvf.OpenScriptCache(base)
	check(err)
	defer primary.Close()
	w, err := catalog.LoadWorld(filepath.Join(filepath.Dir(base), "world.json"))
	check(err)
	q := catalog.QuestCatalog{Source: w.Source, Quests: map[uint32]catalog.QuestDefinition{888: {ID: 888, IsEvent: true, ExposedByNPC: 1, Grade: "[special]", MaximumLevel: 115}}}
	check(installRoadTown(a, &w, &q))
	g := catalog.Gameplay{Source: w.Source, Rules: map[string]catalog.Script{}, ExperienceThresholds: make([]uint64, 114)}
	for _, rule := range []string{"n_quest/questparameter.etc", "etc/sptable.etc"} {
		g.Rules[rule], err = catalog.ReadScript(primary, rule)
		check(err)
	}
	for i := range g.ExperienceThresholds {
		g.ExperienceThresholds[i] = uint64(i + 1)
	}
	loot, err := catalog.ImportPrimevalRoadLoot(a)
	check(err)
	g.Items = loot.Items
	road := &catalog.PrimevalRoad{Loot: loot}
	ctx := context.Background()
	store, err := characters.Open(":memory:")
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.OpenWorld(ctx))
	check(store.EnablePrimevalRoadQuests(&q))
	role, err := store.Create(ctx, "RoadTown", 0, make([]byte, 12))
	check(err)
	other, err := store.Create(ctx, "RoadOther", 1, make([]byte, 12))
	check(err)
	src := w.Source.Checksum
	check(store.MarkTutorialComplete(ctx, role.ID, src))
	_, _, err = store.AddExperience(ctx, role.ID, "road-level", 114, g.Level)
	check(err)
	role.Level = 115
	origin := characters.Position{Town: 38, Area: 1, X: 561, Y: 234, Return: &characters.Position{Town: 38, Area: 0, X: 622, Y: 196}}
	check(store.SavePosition(ctx, role.ID, src, origin))
	town := &world.Session{Store: store, Role: role, Catalog: &w, Position: origin}
	starter := catalog.Starter{Source: w.Source, Professions: []catalog.Profession{{ID: 0, Job: "[fighter]"}}}
	s := quest.Session{Store: store, World: town, Role: role, Starter: &starter, Catalog: &q, Gameplay: &g}
	if !s.HasNPC(2) || !s.HasNPC(400001886) || !s.HasNPC(400001908) {
		t.Fatal("Seria NPCs missing")
	}
	handle := func(id, number uint16) error {
		body := [16]byte{byte(id), 0, byte(number), byte(number >> 8)}
		if id == 34 {
			body[4], body[5], body[8], body[9] = 255, 255, 255, 255
		}
		_, e := s.Handle(id, body[:])
		return e
	}
	reject := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("unexpected success")
		}
	}
	move := func(target, area uint32, x, y uint16) error {
		p := make([]byte, 32)
		binary.LittleEndian.PutUint32(p, target)
		binary.LittleEndian.PutUint32(p[4:], area)
		binary.LittleEndian.PutUint16(p[8:], x)
		binary.LittleEndian.PutUint16(p[10:], y)
		binary.LittleEndian.PutUint32(p[13:], town.Position.Town)
		binary.LittleEndian.PutUint16(p[17:], uint16(town.Position.Area))
		p[12], p[24] = 5, 5
		packets, err := handleRoadTown(road, town, 36, p)
		if err == nil && (len(packets) != 3 || packets[0].ID != 36 || packets[1].ID != 23 || packets[2].ID != 24) {
			t.Fatal("missing town response")
		}
		return err
	}
	if ids := s.Available(nil); !slices.Equal(ids, []uint32{26598}) {
		t.Fatalf("wrong first quests %v", ids)
	}
	reject(handle(31, 26588))
	reject(move(269, 0, 380, 214))
	check(store.AcceptQuest(ctx, other.ID, 26598, src, 0))
	check(handle(31, 26598))
	check(handle(34, 26598))
	check(handle(34, 26598))
	_, err = store.FinishQuest(ctx, other.ID, 26598, src, catalog.QuestReward{Gold: 999}, g.Level)
	reject(err)
	gold, err := store.Gold(ctx, other.ID)
	check(err)
	if gold != 0 {
		t.Fatal("duplicate account reward")
	}
	town.Role.Level = 114
	reject(move(269, 0, 380, 214))
	town.Role.Level = 115
	check(handle(31, 26588))
	reject(handle(32, 26588))
	reject(handle(34, 26588))
	reject(move(269, 1, 120, 214))
	check(move(269, 0, 0, 0))
	if town.Position.X != 380 || town.Position.Y != 214 || !s.HasNPC(400001890) {
		t.Fatal("NPC arrival missing")
	}
	check(s.SettlePosition())
	check(handle(33, 26588))
	check(handle(34, 26588))
	// Recorded before pickup and directly after collecting 490044104.
	poll := [16]byte{33, 0, 0xdd, 0x67, 0x20, 0, 0, 0, 1}
	pickup := [16]byte{33, 0, 0xdd, 0x67, 0x10}
	progress := func(p [16]byte, left uint32) {
		t.Helper()
		rows, err := s.Handle(33, p[:])
		check(err)
		if len(rows) != 1 || rows[0].ID != 33 || len(rows[0].Body) != 7 ||
			binary.LittleEndian.Uint32(rows[0].Body[3:]) != left {
			t.Fatalf("invalid material progress %v", rows)
		}
	}
	_, err = s.Handle(33, poll[:])
	reject(err)
	check(handle(31, 26589))
	progress(poll, 1)
	progress(pickup, 1)
	for _, index := range []int{2, 5, 8, 9, 15} {
		bad := poll
		bad[index]++
		_, err := s.Handle(33, bad[:])
		reject(err)
	}
	reject(handle(32, 26589))
	reject(handle(34, 26589))
	check(move(269, 1, 1050, 214))
	if !s.HasNPC(400001180) || town.Transient {
		t.Fatal("wrong gate state")
	}
	saved, err := store.LoadPosition(ctx, role.ID, src, characters.Position{})
	check(err)
	if !reflect.DeepEqual(saved, origin) {
		t.Fatal("event overwrote Seria save")
	}
	s.InDungeon = true
	progress(poll, 1)
	_, err = store.GrantBagItem(ctx, role.ID, "test-road-material", 490044104, 1, 1, "[quest]")
	check(err)
	progress(pickup, 0)
	progress(poll, 0)
	reject(handle(34, 26589))
	s.InDungeon = false
	progress(pickup, 0)
	reject(handle(34, 26589))
	check(move(269, 0, 90, 214))
	check(handle(34, 26589))
	_, err = s.Handle(33, pickup[:])
	reject(err)
	items, err := store.Items(ctx, role.ID)
	check(err)
	if len(items) != 2 {
		t.Fatalf("expected one quest box and returned material, got %d items", len(items))
	}
	otherQuests, err := store.Quests(ctx, other.ID, src)
	check(err)
	if len(otherQuests) != 3 {
		t.Fatalf("missing synchronized quests: %v", otherQuests)
	}
	for _, state := range otherQuests {
		if state.Status != "completed" || state.Remaining != 0 {
			t.Fatal("stale local progress after account completion")
		}
		reject(store.AcceptQuest(ctx, other.ID, state.ID, src, 0))
	}
	otherItems, err := store.Items(ctx, other.ID)
	check(err)
	if len(otherItems) != 0 {
		t.Fatal("synchronized receipts duplicated the quest items")
	}
	check(move(38, 1, 0, 0))
	if !reflect.DeepEqual(town.Position, origin) {
		t.Fatal("lost Seria return anchor")
	}
	check(move(269, 0, 380, 214))
	_, err = previousRoadTown(road, town, nil)
	check(err)
	if !reflect.DeepEqual(town.Position, origin) {
		t.Fatal("previous village lost Seria return anchor")
	}
}
