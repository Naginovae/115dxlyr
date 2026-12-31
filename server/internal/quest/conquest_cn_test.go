package quest

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/world"
)

func TestConquestPrerequisitesCN(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to the CN catalogue")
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
	ctx := t.Context()
	s, store, _ := gateSession(t)
	role := s.Role.ID
	s.Catalog, s.Starter, s.Gameplay = &qc, &starter, &gp
	if err := store.OpenWorld(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkTutorialComplete(ctx, role, src); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddExperience(ctx, role, "conquest-level", gp.ExperienceForLevel(115), gp.Level); err != nil {
		t.Fatal(err)
	}
	s.Role.Level, s.Role.Fame = 115, 120760
	s.World = &world.Session{Store: store, Role: s.Role, Catalog: &wc, Position: characters.Position{Town: 169, Area: 0, X: 500, Y: 330}}
	if err := s.World.Validate(s.World.Position); err != nil {
		t.Fatal(err)
	}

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
	check := func(id uint16, status string, n uint32) {
		t.Helper()
		qs, err := store.Quests(ctx, role, src)
		if err != nil || !slices.Contains(qs, characters.QuestState{ID: id, Status: status, Remaining: n}) {
			t.Fatalf("quest %d expected %s/%d, got %v: %v", id, status, n, qs, err)
		}
	}
	// Use the world-map C36 form to exercise walkable coordinates and
	// destination restrictions before the quest session sees the new area.
	move := func(to characters.Position) {
		t.Helper()
		from := s.World.Position
		p := make([]byte, 32)
		binary.LittleEndian.PutUint32(p, to.Town)
		binary.LittleEndian.PutUint32(p[4:], to.Area)
		binary.LittleEndian.PutUint16(p[8:], to.X)
		binary.LittleEndian.PutUint16(p[10:], to.Y)
		p[12], p[24] = 5, 5
		binary.LittleEndian.PutUint32(p[13:], from.Town)
		binary.LittleEndian.PutUint16(p[17:], uint16(from.Area))
		if _, err := s.World.Handle(36, p); err != nil || s.World.Position != to {
			t.Fatalf("C36 %+v to %+v: %v, got %+v", from, to, err, s.World.Position)
		}
		if err := s.SettlePosition(); err != nil {
			t.Fatal(err)
		}
	}
	request(31, 22599, false)
	if err := store.AcceptQuest(ctx, role, 21237, src, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FinishQuest(ctx, role, 21237, src, catalog.QuestReward{}, gp.Level); err != nil {
		t.Fatal(err)
	}
	request(31, 22600, false)
	for _, step := range []struct {
		id  uint16
		pos characters.Position
	}{
		{22599, characters.Position{Town: 168, Area: 4, X: 1041, Y: 260}},
		{22600, characters.Position{Town: 199, Area: 1, X: 807, Y: 265}},
		{22949, characters.Position{Town: 218, Area: 1, X: 500, Y: 290}},
	} {
		request(31, step.id, true)
		request(33, step.id, false)
		request(34, step.id, false)
		check(step.id, "accepted", 1)
		move(step.pos)
		check(step.id, "accepted", 0)
		request(33, step.id, true)
		request(34, step.id, true)
		check(step.id, "completed", 0)
		t.Logf("quest %d completed at %d/%d (%d,%d)", step.id, step.pos.Town, step.pos.Area, step.pos.X, step.pos.Y)
	}
}
