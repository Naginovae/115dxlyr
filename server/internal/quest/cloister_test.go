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

func TestCloisterQuestChainCN(t *testing.T) {
	dir, name := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_CLOISTER_CACHE")
	if dir == "" || name == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR and DNF_TEST_CLOISTER_CACHE for the native quest chain")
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
	if _, err := catalog.InstallCloister(a, &wc, &qc); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	s, store, _ := gateSession(t)
	s.Catalog, s.Starter, s.Gameplay = &qc, &starter, &gp
	if err := store.EnableCloisterQuests(&qc); err != nil {
		t.Fatal(err)
	}
	if err := store.OpenWorld(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkTutorialComplete(ctx, s.Role.ID, src); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddExperience(ctx, s.Role.ID, "cloister-level", gp.ExperienceForLevel(115), gp.Level); err != nil {
		t.Fatal(err)
	}
	room := characters.Position{Town: 38, Area: 1, X: 561, Y: 234}
	hall := characters.Position{Town: catalog.CloisterTown, Area: 0, X: 780, Y: 300}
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
	s.Role.Level = 109
	request(31, 26533, false)
	s.Role.Level = 115
	request(31, 26534, false)
	s.World.Position = hall
	request(31, 26533, false)
	s.World.Position = room
	request(31, 26533, true)
	check(26533, "accepted", 0)
	request(34, 26533, true)
	s.World.Position = hall
	request(31, 26534, false)

	s.World.Position = room
	request(31, 26534, true)
	s.World.Position = hall
	request(33, 26534, false)
	request(34, 26534, false)
	check(26534, "accepted", 1)
	s.World.Position = room
	if err := s.SettlePosition(); err != nil {
		t.Fatal(err)
	}
	check(26534, "accepted", 0)
	s.World.Position = hall
	request(34, 26534, false)
	s.World.Position = room
	request(34, 26534, true)
	before, err := store.Gold(ctx, s.Role.ID)
	if err != nil {
		t.Fatal(err)
	}
	// C34 retries replay the receipt, never its credit.
	request(34, 26534, true)
	after, err := store.Gold(ctx, s.Role.ID)
	if err != nil || after != before {
		t.Fatal("duplicate quest payout", before, after, err)
	}
	check(26534, "completed", 0)
}
