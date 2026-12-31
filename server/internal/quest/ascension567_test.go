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

func TestAscension567QuestRoute(t *testing.T) {
	base, current := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if base == "" || current == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE and DNF_TEST_567_CACHE")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func(path string) *pvf.Archive {
		a, err := pvf.OpenInspectionCache(path)
		check(err)
		a.SetPermanentItems(true)
		t.Cleanup(func() { a.Close() })
		return a
	}
	a, events := open(base), open(current)
	w, err := catalog.LoadWorld(filepath.Join(filepath.Dir(base), "world.json"))
	check(err)
	q := catalog.QuestCatalog{Source: w.Source, Quests: map[uint32]catalog.QuestDefinition{}}
	g := catalog.Gameplay{Source: w.Source, Items: map[uint32]catalog.Item{}, Rules: map[string]catalog.Script{}, ExperienceThresholds: make([]uint64, 114)}
	for _, key := range []string{"n_quest/questparameter.etc", "etc/sptable.etc"} {
		g.Rules[key], err = catalog.ReadScript(a, key)
		check(err)
	}
	for i := range g.ExperienceThresholds {
		g.ExperienceThresholds[i] = uint64(i + 1)
	}
	check(catalog.InstallAscension567(events, &w, &q, &g))
	store, err := characters.Open(":memory:")
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.OpenWorld(ctx))
	check(store.EnableAscension567Quests(&q))
	src := q.Source.Checksum
	room := characters.Position{Town: 38, Area: 1}
	issuer := characters.Position{Town: catalog.Ascension567Town, Area: 1}
	recipient := characters.Position{Town: catalog.Ascension567Town, Area: 0}
	starter := catalog.Starter{Source: q.Source, Professions: []catalog.Profession{{ID: 0, Job: "[fighter]"}}}
	session := func(name string) *Session {
		r, e := store.Create(ctx, name, 0, make([]byte, 12))
		check(e)
		check(store.MarkTutorialComplete(ctx, r.ID, src))
		_, _, e = store.AddExperience(ctx, r.ID, "level-"+name, 114, g.Level)
		check(e)
		r.Level = 115
		town := &world.Session{Role: r, Store: store, Catalog: &w, Position: room}
		return &Session{Role: r, World: town, Store: store, Catalog: &q, Gameplay: &g, Starter: &starter}
	}
	s, alt := session("Scene"), session("Alternate")
	request := func(s *Session, op, id uint16, want bool) {
		t.Helper()
		p := make([]byte, 16)
		binary.LittleEndian.PutUint16(p, op)
		binary.LittleEndian.PutUint16(p[2:], id)
		if op == 34 {
			copy(p[4:], []byte{255, 255, 1, 0, 255, 255})
		}
		packets, e := s.Handle(op, p)
		if (e == nil) != want {
			t.Fatalf("C%d quest %d at %d/%d success=%t: %v", op, id, s.World.Position.Town, s.World.Position.Area, want, e)
		}
		if want && !slices.ContainsFunc(packets, func(p Packet) bool {
			return p.ID == op && p.Kind == 1 && len(p.Body) >= 3 && p.Body[0] == 1 && binary.LittleEndian.Uint16(p.Body[1:]) == id
		}) {
			t.Fatalf("missing C%d ACK for %d", op, id)
		}
	}
	state := func(s *Session, id uint16, status string, n uint32) {
		t.Helper()
		qs, e := s.visibleStates(ctx)
		check(e)
		if !slices.Contains(qs, characters.QuestState{ID: id, Status: status, Remaining: n}) {
			t.Fatalf("quest %d expected %s/%d got %+v", id, status, n, qs)
		}
	}
	material := func(want uint32) {
		t.Helper()
		rows, e := store.Items(ctx, s.Role.ID)
		check(e)
		var n uint32
		for _, it := range rows {
			if it.Template == 490045100 {
				if it.Space != 0 || it.Slot < 177 || it.Slot > 232 {
					t.Fatalf("wrong quest item page %+v", it)
				}
				n += it.Quantity
			}
		}
		if n != want {
			t.Fatalf("quest item count %d want %d", n, want)
		}
	}
	if !slices.Equal(s.Available(nil), []uint32{26606}) {
		t.Fatal("unexpected initial quest list", s.Available(nil))
	}
	s.Role.Level = 114
	request(s, 31, 26606, false)
	s.Role.Level = 115
	s.World.Position = issuer
	request(s, 31, 26606, false)
	request(s, 31, 26607, false)
	s.World.Position = room
	request(s, 31, 26606, true)
	request(s, 33, 26606, false)
	request(s, 34, 26606, false)
	if _, e := s.CompleteAscensionScene567(); e == nil {
		t.Fatal("scene credited in town")
	}
	s.InDungeon = true
	check(s.ClearMap(400008227))
	check(s.SettlePosition())
	state(s, 26606, "accepted", 1)
	request(s, 34, 26606, false)
	request(s, 32, 26606, false)
	s.InDungeon = false
	// Re-enter from the issuer after retreat; no second acceptance is needed.
	request(s, 31, 26606, true)
	if pending, e := s.AscensionScenePending567(); !pending || e != nil {
		t.Fatal("resume", pending, e)
	}
	s.InDungeon = true
	packets, e := s.CompleteAscensionScene567()
	check(e)
	for _, id := range []uint16{34, 291, 342, 21} {
		if !slices.ContainsFunc(packets, func(p Packet) bool { return p.ID == id }) {
			t.Fatalf("missing scene update %d", id)
		}
	}
	if _, e = s.CompleteAscensionScene567(); e == nil {
		t.Fatal("repeated scene")
	}
	if pending, e := s.AscensionScenePending567(); pending || e != nil {
		t.Fatal("completed scene pending", e)
	}
	state(alt, 26606, "completed", 0)
	s.InDungeon = false
	request(s, 31, 26607, false)
	s.World.Position = issuer
	request(s, 31, 26607, true)
	s.World.Position = recipient
	request(s, 34, 26607, false)
	material(0)
	s.World.Position = issuer
	request(s, 34, 26607, true)
	request(s, 34, 26607, true)
	material(2)
	alt.World.Position = issuer
	qs, err := alt.visibleStates(ctx)
	check(err)
	if slices.Contains(alt.Available(qs), 26608) {
		t.Fatal("other role offered the courier quest")
	}
	request(alt, 31, 26608, false)
	request(s, 31, 26609, false)
	request(s, 31, 26608, true)
	request(s, 33, 26608, false)
	walkPoll := func(id uint16) {
		t.Helper()
		req := make([]byte, 16)
		binary.LittleEndian.PutUint16(req, 33)
		binary.LittleEndian.PutUint16(req[2:], id)
		req[4] = 0x10
		replies, e := s.Handle(33, req)
		check(e)
		if len(replies) != 1 || replies[0].ID != 33 || replies[0].Kind != 1 || len(replies[0].Body) != 7 ||
			replies[0].Body[0] != 1 || binary.LittleEndian.Uint16(replies[0].Body[1:]) != id || binary.LittleEndian.Uint32(replies[0].Body[3:]) != 1 {
			t.Fatalf("unexpected pending response %+v", replies)
		}
		state(s, id, "accepted", 1)
	}
	walkPoll(26608)
	request(s, 34, 26608, false)
	material(2)
	s.World.Position = recipient
	check(s.SettlePosition())
	state(s, 26608, "accepted", 0)
	s.World.Position = issuer
	request(s, 34, 26608, false)
	s.World.Position = recipient
	request(s, 31, 26609, false) // missing prerequisite even in the handoff room
	request(s, 31, 26608, false)
	request(s, 33, 26608, true)
	request(s, 34, 26608, true)
	request(s, 34, 26608, true)
	material(0)
	s.World.Position = room
	request(s, 31, 26609, false)
	s.World.Position = recipient
	s.InDungeon = true
	request(s, 31, 26609, false)
	s.InDungeon = false
	s.World.Transient = true
	request(s, 31, 26609, false)
	s.World.Transient = false
	request(s, 31, 26609, true)
	request(s, 31, 26609, true)
	walkPoll(26609)
	request(s, 33, 26609, false)
	request(s, 34, 26609, false)
	if sent, e := store.ClaimAscension567(ctx, s.Role.ID, src); e != nil || sent {
		t.Fatal("claimed before reaching the inner NPC", sent, e)
	}
	s.World.Position = issuer
	check(s.SettlePosition())
	state(s, 26609, "accepted", 0)
	request(s, 33, 26609, true)
	request(s, 31, 26609, true)
	request(s, 34, 26609, true)
	state(alt, 26609, "completed", 0)
	request(alt, 31, 26609, false)
	sent, err := store.ClaimAscension567(ctx, s.Role.ID, src)
	check(err)
	if !sent {
		t.Fatal("missing 2799 claim")
	}
	sent, err = store.ClaimAscension567(ctx, alt.Role.ID, src)
	check(err)
	if sent {
		t.Fatal("duplicate account reward")
	}
}
