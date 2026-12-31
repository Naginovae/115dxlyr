package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func destiny3Trial567(t *testing.T, now time.Time) *destiny3Run {
	t.Helper()
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip("requires the restored CN 56.7.15 event catalogs")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	store, err := characters.Open(":memory:")
	check(err)
	t.Cleanup(func() { store.Close() })
	check(store.OpenWorld(ctx))
	check(store.OpenGameplay(ctx))
	check(store.OpenQuests(ctx))
	check(store.OpenMail(ctx))
	w, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(err)
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	road, err := pvf.OpenInspectionCache(filepath.Join(dir, "primeval-56515.db"))
	check(err)
	defer road.Close()
	check(installRoadTown(road, &w, &q))
	base, err := pvf.OpenInspectionCache(filepath.Join(dir, "events-56715.db"))
	check(err)
	defer base.Close()
	check(catalog.ApplyQuests567(&q, base))
	cache := filepath.Join(dir, "destiny3-56715.db")
	var d catalog.Dungeon
	check(installDestiny3Town(cache, &w, &q, store, &d, true))
	var g catalog.Gameplay
	rules, err := loadDestiny3Rules(cache, q.Source.Checksum, &g, true)
	check(err)
	check(rules.installClearItem(&g))
	if len(g.Items) != 1 || !g.Items[490043860].Stackable || len(g.TimedItems) != 1 || g.TimedItems[0] != 490043860 {
		t.Fatal("phase recovery item missing from permanent inventory, duplicated or unrelated relics installed")
	}
	for _, c := range g.Items[490043860].Source.Cells {
		if pvf.IsItemExpiryTag(c.Text) {
			t.Fatal("expired reward item", c.Text)
		}
	}
	bad := catalog.Gameplay{Items: map[uint32]catalog.Item{490043860: {Kind: "[material]"}}}
	if rules.installClearItem(&bad) == nil || len(bad.TimedItems) != 0 || bad.Items[490043860].Kind != "[material]" {
		t.Fatal("conflicting reward changed the inventory")
	}
	role, err := store.Create(ctx, "Trial", 0, make([]byte, 12))
	check(err)
	role.Level = 115
	check(store.AcceptQuest(ctx, role.ID, catalog.Destiny3Clear, q.Source.Checksum, 1))
	town := &world.Session{Catalog: &w, Role: role, Store: store, Position: characters.Position{
		Town: catalog.Destiny3Town, X: 672, Y: 357,
	}}
	scene, _, err := enterDestiny3(d, role, town, nil)
	check(err)
	r := rules.start(scene, now)
	if r.node(destiny3NodeReport(0, 0), now) == nil {
		t.Fatal("progress before C37")
	}
	_, err = scene.Handle(37, make([]byte, 16))
	check(err)
	for i, board := range r.boards {
		if n, ok := rules.grids.Node(i+1, int(board[0]), int(board[1]), 0); !ok || n.Type != 1 {
			t.Fatalf("phase %d started on invalid board %v", i, board)
		}
	}
	// Cover both the short and long boards deterministically after checking
	// that the live board selection chose five valid starts.
	r.boards = [5][2]byte{{0, 0}, {2, 0}, {8, 4}, {7, 1}, {9, 3}}
	return r
}

func destiny3NodeReport(stage, id int) []byte {
	b := make([]byte, 16)
	b[0], b[1], b[2] = 120, byte(stage), byte(id)
	return b
}

func verifyDestiny3Progress(t *testing.T, r *destiny3Run, now time.Time, stages int, points uint32) {
	t.Helper()
	ctx, s, role := t.Context(), r.scene.Store, r.scene.Role
	balance, err := s.Destiny3Status(ctx, role, now)
	if err != nil || balance.Total != points || r.completed != stages || r.earned != points {
		t.Fatalf("expected %d stages and %d points, got %d, %d, %+v: %v", stages, points, r.completed, r.earned, balance, err)
	}
	mails, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(mails) != stages {
		t.Fatalf("mail count %d for %d stages: %v", len(mails), stages, err)
	}
	for i := range balance.Paid {
		if balance.Paid[i] != (i < stages) {
			t.Fatal("unexpected daily payment mask", balance.Paid)
		}
	}
	for _, m := range mails {
		if m.Attachment.Template != 490043860 || m.Attachment.Count != 2 {
			t.Fatal("incorrect phase reward", m.Attachment)
		}
	}
	want := characters.QuestState{ID: catalog.Destiny3Clear, Status: "accepted", Remaining: 1}
	if stages == 5 {
		want.Remaining = 0
	}
	qs, err := s.Quests(ctx, role, r.rules.source)
	if err != nil || len(qs) != 1 || qs[0] != want {
		t.Fatalf("quest state after %d stages: %v, want %v, %v", stages, qs, want, err)
	}
}

// Walk one legal route through the actual script. The request counters are
// intentionally unrealistic: neither is a source of points or item counts.
func clearDestiny3Board(t *testing.T, r *destiny3Run, now time.Time, stage int) uint32 {
	t.Helper()
	board := r.boards[stage]
	var score uint32
	for id, steps := 0, 0; steps < 16; steps++ {
		n, ok := r.rules.grids.Node(stage+1, int(board[0]), int(board[1]), id)
		if !ok {
			t.Fatalf("missing node %d on phase %d", id, stage)
		}
		b := destiny3NodeReport(stage, id)
		if steps == 1 {
			b[7] = 1 // The first traversal can carry a special node flag.
		}
		binary.LittleEndian.PutUint32(b[3:], 900000)
		binary.LittleEndian.PutUint32(b[8:], 999999)
		if err := r.node(b, now); err != nil {
			t.Fatalf("phase %d, node %d: %v", stage, id, err)
		}
		score += r.rules.rewards.NodePoints[stage][n.Type]
		before := *r
		if err := r.node(b, now); err != nil || *r != before {
			t.Fatalf("replay changed phase %d node %d: %v", stage, id, err)
		}
		if n.Type == 3 {
			return score
		}
		if len(n.Next) == 0 || r.completed != stage {
			t.Fatal("paid at a nonterminal node", n)
		}
		id = n.Next[len(n.Next)-1]
	}
	t.Fatal("route never reached the terminal node")
	return 0
}

func TestDestiny3Progress567(t *testing.T) {
	now := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	r := destiny3Trial567(t, now)
	var total uint32
	for stage := range r.boards {
		total += clearDestiny3Board(t, r, now, stage)
		verifyDestiny3Progress(t, r, now, stage+1, total)
	}
	report := make([]byte, 16)
	report[0] = 4
	got, err := r.result(report)
	u32 := binary.LittleEndian.Uint32
	if err != nil || !r.finished || len(got) != 58 || got[0] != 1 || u32(got[1:]) != 5 || u32(got[5:]) != total {
		t.Fatalf("unexpected full result %x, %v", got, err)
	}
	for i := 0; i < 5; i++ {
		if u32(got[9+8*i:]) != 490043860 || u32(got[13+8*i:]) != 2 {
			t.Fatalf("wrong phase %d payout in %x", i, got)
		}
	}
	if again, err := r.result(report[:8]); err != nil || !bytes.Equal(again, got) {
		t.Fatal("result replay", again, err)
	}
	if err := r.node(destiny3NodeReport(4, 15), now); err != nil {
		t.Fatal("boss replay", err)
	}
	verifyDestiny3Progress(t, r, now, 5, total)
}

func TestDestiny3AllBoards567(t *testing.T) {
	now := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	base := destiny3Trial567(t, now)
	var total uint32
	// Traverse all 70 legal (phase, board, preset) combinations on the same
	// account. The two wider pools have twenty choices, the others ten.
	for run := 0; run < 20; run++ {
		at := now.Add(time.Duration(run+1) * time.Minute)
		r := base.rules.start(base.scene, at)
		for stage, choices := range r.rules.choices {
			if len(choices) != [...]int{10, 10, 20, 10, 20}[stage] {
				t.Fatal("wrong grid pool", stage, len(choices))
			}
			r.boards[stage] = choices[run%len(choices)]
			total = min(total+clearDestiny3Board(t, r, at, stage), r.rules.rewards.MaxAngel)
			if (r.relics[stage].item != 0) != (run*len(r.boards)+stage < 24) {
				t.Fatal("unexpected relic availability", run, stage, r.relics[stage])
			}
			if run > 0 && r.paid[stage] != [2]uint32{} {
				t.Fatal("same-day double payout", run, stage)
			}
		}
		if _, err := r.result([]byte{4, 0, 0, 0, 0, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
	}
	status, err := base.scene.Store.Destiny3Status(t.Context(), base.scene.Role, now)
	// Twenty same-day runs exceed the lifetime amount in raw route points.
	// The 56.7.15 weekly allowance limits the actual credit to 10,000.
	if err != nil || status.Total != 10000 || total != base.rules.rewards.MaxAngel {
		t.Fatal("unexpected cumulative account balance", status, total, err)
	}
	profile, err := base.scene.Store.Destiny3Profile(t.Context(), base.scene.Role, now, base.rules.rewards, base.rules.source, nil)
	if err != nil || profile.Weekly != status.Total || profile.Total != status.Total {
		t.Fatal("wrong destiny III weekly profile", profile, err)
	}
	seen := map[uint32]bool{}
	for _, id := range profile.Owned {
		if seen[id] || base.rules.rewards.Relics[id] == 0 {
			t.Fatal("invalid or duplicate relic", profile.Owned)
		}
		seen[id] = true
	}
	mails, err := base.scene.Store.PendingCNMail(t.Context(), base.scene.Role, true)
	if err != nil || len(mails) != 5 {
		t.Fatal("expected five daily mails", len(mails), err)
	}
}

func TestDestiny3Progress567Partial(t *testing.T) {
	now := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	r := destiny3Trial567(t, now)
	reject := func(b []byte) {
		t.Helper()
		before := *r
		if err := r.node(b, now); err == nil || before != *r {
			t.Fatalf("invalid progress accepted or changed run: %x", b)
		}
	}
	reject(destiny3NodeReport(0, 10))
	reject(destiny3NodeReport(1, 0))
	if err := r.node(destiny3NodeReport(0, 0), now); err != nil {
		t.Fatal(err)
	}
	reject(destiny3NodeReport(0, 10))
	if _, err := r.result([]byte{4, 0, 0, 0, 0, 0, 0, 0}); err == nil || r.finished {
		t.Fatal("premature final result")
	}
	verifyDestiny3Progress(t, r, now, 0, 0)
	total := clearDestiny3Board(t, r, now, 0)
	if err := r.node(destiny3NodeReport(1, 0), now); err != nil {
		t.Fatal(err)
	}
	if _, err := r.result(make([]byte, 8)); err == nil || r.finished {
		t.Fatal("stale result closed the next stage")
	}
	got, err := r.result([]byte{1, 0, 0, 0, 0, 0, 0, 0})
	u32 := binary.LittleEndian.Uint32
	if err != nil || !r.finished || len(got) != 58 || u32(got[1:]) != 1 || u32(got[5:]) != total ||
		u32(got[9:]) != 490043860 || u32(got[13:]) != 2 || u32(got[17:]) != 0xffffffff || u32(got[21:]) != 0 {
		t.Fatalf("unexpected partial result %x, %v", got, err)
	}
	reject(destiny3NodeReport(1, 1))
	verifyDestiny3Progress(t, r, now, 1, total)
}

func TestDestiny3Progress567BeforeFirstBoss(t *testing.T) {
	now := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	r := destiny3Trial567(t, now)
	for _, id := range []int{0, 1} {
		if err := r.node(destiny3NodeReport(0, id), now); err != nil {
			t.Fatal(err)
		}
	}
	if r.score == 0 {
		t.Fatal("expected uncommitted combat score")
	}
	got, err := r.result(make([]byte, 8))
	if err != nil || !r.finished || len(got) != 58 || got[0] != 1 || binary.LittleEndian.Uint64(got[1:]) != 0 {
		t.Fatalf("unexpected zero-clear result %x, %v", got, err)
	}
	for i := range r.paid {
		if binary.LittleEndian.Uint64(got[9+8*i:]) != 0xffffffff {
			t.Fatal("unearned result item", i)
		}
	}
	verifyDestiny3Progress(t, r, now, 0, 0)
}
