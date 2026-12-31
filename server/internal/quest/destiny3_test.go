package quest

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestDestiny3RejectsUnverifiedDungeonGoal(t *testing.T) {
	d := catalog.QuestDefinition{
		ID: catalog.Destiny3Clear, Kind: "[clear a dungeon]", IsEvent: true,
		ObjectiveCells: []pvf.Token{gateNum(400002337), gateNum(-1)},
	}
	if ObjectiveSupported(d) {
		t.Fatal("quest ID and dungeon ID alone activated the event")
	}
}

func TestDestiny3QuestChainCN(t *testing.T) {
	dir, name := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if dir == "" || name == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR and DNF_TEST_DESTINY3_CACHE for the native quest chain")
	}
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	src := qc.Source.Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	if err != nil {
		t.Fatal(err)
	}
	gp, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	if err != nil {
		t.Fatal(err)
	}
	wc, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := pvf.OpenInspectionCache(name)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := catalog.InstallDestiny3Town(a, &wc, &qc); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	s, store, _ := gateSession(t)
	s.Catalog, s.Starter, s.Gameplay = &qc, &starter, &gp
	if err := store.EnableDestiny3Quests(&qc); err != nil {
		t.Fatal(err)
	}
	if err := store.OpenWorld(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkTutorialComplete(ctx, s.Role.ID, src); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddExperience(ctx, s.Role.ID, "destiny3-level", gp.ExperienceForLevel(115), gp.Level); err != nil {
		t.Fatal(err)
	}
	room := characters.Position{Town: 38, Area: 1}
	hall := characters.Position{Town: catalog.Destiny3Town, Area: 0}
	s.World = &world.Session{Store: store, Catalog: &wc, Position: room}
	request := func(cmd, id uint16, success bool) {
		t.Helper()
		p := make([]byte, 16)
		binary.LittleEndian.PutUint16(p, cmd)
		binary.LittleEndian.PutUint16(p[2:], id)
		if cmd == 34 {
			copy(p[4:], []byte{255, 255, 1, 0, 255, 255})
		}
		out, err := s.Handle(cmd, p)
		if (err == nil) != success {
			t.Fatalf("C%d quest %d at %+v expected success %t: %v", cmd, id, s.World.Position, success, err)
		}
		if success && !slices.ContainsFunc(out, func(v Packet) bool {
			return v.Kind == 1 && v.ID == cmd && len(v.Body) >= 3 && v.Body[0] == 1 && binary.LittleEndian.Uint16(v.Body[1:]) == id
		}) {
			t.Fatalf("quest %d missing S%d success", id, cmd)
		}
	}
	check := func(id uint16, status string, remaining uint32) {
		t.Helper()
		qs, err := store.Quests(ctx, s.Role.ID, src)
		if err != nil || !slices.Contains(qs, characters.QuestState{ID: id, Status: status, Remaining: remaining}) {
			t.Fatalf("quest %d expected %s/%d, got %v: %v", id, status, remaining, qs, err)
		}
	}
	s.Role.Level = 114
	request(31, 26585, false)
	s.Role.Level = 115
	request(31, 26586, false)
	s.World.Position = hall
	request(31, 26585, false)
	s.World.Position = room
	request(31, 26585, true)
	check(26585, "accepted", 0)
	request(34, 26585, true)
	s.World.Position = hall
	request(31, 26586, false)
	request(31, 26587, false)
	s.World.Position = room
	request(31, 26586, true)
	request(33, 26586, false)
	request(34, 26586, false)
	check(26586, "accepted", 1)
	s.World.Position = hall
	if err := s.SettlePosition(); err != nil {
		t.Fatal(err)
	}
	check(26586, "accepted", 0)
	s.World.Position = room
	request(34, 26586, false)
	s.World.Position = hall
	request(34, 26586, true)
	if err := s.ClearDestiny3(400002337); err != nil {
		t.Fatal(err)
	}
	s.World.Position = room
	request(31, 26587, false)
	s.World.Position = hall
	request(31, 26587, true)
	if err := s.ClearMap(400002337); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearDestiny3(400002338); err != nil {
		t.Fatal(err)
	}
	request(33, 26587, false)
	request(34, 26587, false)
	check(26587, "accepted", 1)
	s.InDungeon = true
	if err := s.ClearDestiny3(400002337); err != nil || !s.Dirty {
		t.Fatalf("final dungeon clear dirty=%t: %v", s.Dirty, err)
	}
	check(26587, "accepted", 0)
	alt, err := store.Create(ctx, "DestinyAlt", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	altCompleted := func(ids ...uint16) {
		t.Helper()
		qs, err := store.Quests(ctx, alt.ID, src)
		if err != nil || len(qs) != len(ids) {
			t.Fatalf("account quests expected %v, got %v: %v", ids, qs, err)
		}
		for _, id := range ids {
			if !slices.Contains(qs, characters.QuestState{ID: id, Status: "completed"}) {
				t.Fatalf("missing shared completion %d in %v", id, qs)
			}
		}
	}
	altCompleted(26585, 26586)
	request(33, 26587, true)
	request(34, 26587, false)
	s.InDungeon = false
	s.World.Position = room
	request(34, 26587, false)
	s.World.Position = hall
	request(34, 26587, true)
	check(26587, "completed", 0)
	altCompleted(26585, 26586, 26587)
	before, err := store.Gold(ctx, s.Role.ID)
	if err != nil {
		t.Fatal(err)
	}
	request(34, 26587, true)
	if after, err := store.Gold(ctx, s.Role.ID); err != nil || before != after {
		t.Fatalf("replaying completion changed gold %d to %d: %v", before, after, err)
	}
}
