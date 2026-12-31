package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/world"
)

// Only work with a private copy. The actual saves and catalogs remain untouched.
func ascensionReplaySession567(t *testing.T, snapshot string) (*quest.Session, *catalog.Dungeon) {
	t.Helper()
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	data, err := os.ReadFile(snapshot)
	check(err)
	db := filepath.Join(t.TempDir(), "scene.sqlite")
	check(os.WriteFile(db, data, 0600))
	store, err := characters.Open(db)
	check(err)
	t.Cleanup(func() { store.Close() })
	check(store.OpenGameplay(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.OpenWorld(ctx))
	dir := os.Getenv("DNF_TEST_567_BASE")
	a, err := pvf.OpenInspectionCache(os.Getenv("DNF_TEST_567_CACHE"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	w, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(err)
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), w.Source.Checksum)
	check(err)
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), starter.Source.Checksum)
	check(err)
	road, err := pvf.OpenInspectionCache(filepath.Join(dir, "primeval-56515.db"))
	check(err)
	defer road.Close()
	road.SetPermanentItems(true)
	check(installRoadTown(road, &w, &q))
	check(catalog.ApplyQuests567(&q, a))
	check(catalog.InstallAscension567(a, &w, &q, &g))
	check(store.EnableAscension567Quests(&q))
	d, err := catalog.LoadAscensionScene567(a)
	check(err)
	roles, err := store.List(ctx)
	check(err)
	var r characters.Role
	for _, candidate := range roles {
		if candidate.ID == 3 {
			r = candidate
		}
	}
	total, err := store.TotalExperience(ctx, r.ID)
	check(err)
	r.Level = g.Level(total)
	pos, err := store.LoadPosition(ctx, r.ID, w.Source.Checksum, characters.Position{})
	check(err)
	town := &world.Session{Catalog: &w, Role: r, Position: pos, Store: store}
	qs := &quest.Session{Role: r, World: town, Store: store, Catalog: &q, Gameplay: &g, Starter: &starter}
	return qs, d
}

func TestAscension567ReportedHandoff(t *testing.T) {
	path := os.Getenv("DNF_TEST_ASCENSION_HANDOFF_567")
	if path == "" {
		t.Skip("requires the offline save just after turn-in of 26608")
	}
	qs, _ := ascensionReplaySession567(t, path)
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	move := func(area uint32) []quest.Packet {
		t.Helper()
		p := make([]byte, 32)
		binary.LittleEndian.PutUint32(p, 277)
		binary.LittleEndian.PutUint32(p[4:], area)
		x, y, _ := qs.World.Catalog.Areas[catalog.AreaKey(277, area)].Ascension567Landing()
		binary.LittleEndian.PutUint16(p[8:], x)
		binary.LittleEndian.PutUint16(p[10:], y)
		binary.LittleEndian.PutUint32(p[13:], qs.World.Position.Town)
		binary.LittleEndian.PutUint16(p[17:], uint16(qs.World.Position.Area))
		_, e := ascensionTown567(qs.World, 36, p)
		check(e)
		packets, e := ascensionPosition567(qs)
		check(e)
		return packets
	}
	move(0)
	// Five consecutive C31 attempts were refused here at 18:34:56–18:35:30.
	accept := make([]byte, 16)
	copy(accept, []byte{0x1f, 0, 0xf1, 0x67})
	for i := 0; i < 5; i++ {
		out, e := qs.Handle(31, accept)
		check(e)
		if len(out) == 0 || out[0].ID != 31 || out[0].Kind != 1 || string(out[0].Body) != "\x01\xf1\x67\x01\x00\x00\x00\x00" {
			t.Fatalf("attempt %d bad C31 response %+v", i, out)
		}
		if i == 0 && (len(out) < 2 || out[1].ID != 12) {
			t.Fatal("missing directions to the inner room")
		}
	}
	finish := make([]byte, 16)
	copy(finish, []byte{34, 0, 0xf1, 0x67, 255, 255, 1, 0, 255, 255})
	if _, e := qs.Handle(34, finish); e == nil {
		t.Fatal("completed in the wrong room")
	}
	out := move(1)
	if len(out) != 3 || out[0].ID != 291 || out[1].ID != 342 || out[2].ID != 21 || len(out[0].Body) < 8 ||
		string(out[0].Body[:8]) != "\x01\x00\xf1\x67\x00\x00\x00\x00" || qs.Dirty {
		t.Fatal("did not immediately mark 26609 ready on changing areas")
	}
	still, e := ascensionPosition567(qs)
	check(e)
	if len(still) != 0 {
		t.Fatal("repeated movement refreshed every trigger")
	}
	for _, first := range []bool{true, false} {
		_, e = qs.Handle(34, finish)
		check(e)
		sent, e := qs.Store.ClaimAscension567(t.Context(), qs.Role.ID, qs.Catalog.Source.Checksum)
		check(e)
		if sent != first {
			t.Fatalf("new mail=%v, want %v", sent, first)
		}
	}
}

func TestAscension567ReportedScene(t *testing.T) {
	root := os.Getenv("DNF_TEST_ASCENSION_REPLAY_567")
	if root == "" {
		t.Skip("requires an offline snapshot and the Dec 30 scene trace")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	qs, d := ascensionReplaySession567(t, filepath.Join(root, "december-after-scene.sqlite"))
	town := qs.World
	read := func(i, op int) []byte {
		p, e := os.ReadFile(filepath.Join(root, "scene-replay", fmt.Sprintf("%02d-%d.dat", i, op)))
		check(e)
		return p
	}
	if !ascensionRetry567(town, 36, read(0, 36), qs) {
		t.Fatal("retry not available to the original character")
	}
	scene, _, err := enterAscension567(d, qs)
	check(err)
	for i, op := range []int{37, 45, 33, 37, 45, 37, 39} {
		p := read(i+1, op)
		if op == 33 {
			if !ascensionMidScene567(scene, qs, p) {
				t.Fatal("wrong progress phase")
			}
			continue
		}
		_, err = scene.Handle(uint16(op), p)
		check(err)
	}
	out, err := ascensionReturn567(scene, qs, read(8, 72))
	check(err)
	if len(out) < 5 || out[0].ID != 72 || out[1].ID != 3 || out[2].ID != 23 || out[3].ID != 24 ||
		town.Position.Town != 277 || town.Position.Area != 1 || scene.Active || qs.InDungeon {
		t.Fatal("scene left the player in the dungeon")
	}
	states, err := qs.Store.Quests(t.Context(), qs.Role.ID, qs.Catalog.Source.Checksum)
	check(err)
	for _, state := range states {
		if state.ID == 26606 && state.Status == "completed" {
			p := make([]byte, 16)
			binary.LittleEndian.PutUint16(p, 31)
			binary.LittleEndian.PutUint16(p[2:], 26607)
			_, err = qs.Handle(31, p)
			check(err)
			return
		}
	}
	t.Fatal("quest 26606 not completed")
}

func TestAscension567SceneTownAndMail(t *testing.T) {
	for _, route := range []string{"all_layers", "native_exit_then_transition", "native_C45_C33_C37_C45_C37_C39_C72"} {
		t.Run(route, func(t *testing.T) { testAscensionSceneRoute567(t, route) })
	}
}

func testAscensionSceneRoute567(t *testing.T, route string) {
	ctx := t.Context()
	base, events := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if base == "" || events == "" {
		t.Skip("requires CN script and 56.7.15 activity caches")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, err := pvf.OpenInspectionCache(events)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	b, err := pvf.OpenInspectionCache(base)
	check(err)
	defer b.Close()
	w, err := catalog.LoadWorld(filepath.Join(filepath.Dir(base), "world.json"))
	check(err)
	q := catalog.QuestCatalog{Source: w.Source, Quests: map[uint32]catalog.QuestDefinition{}}
	g := catalog.Gameplay{Source: w.Source, Items: map[uint32]catalog.Item{}, Rules: map[string]catalog.Script{}, ExperienceThresholds: make([]uint64, 114)}
	for i := range g.ExperienceThresholds {
		g.ExperienceThresholds[i] = uint64(i + 1)
	}
	for _, key := range []string{"n_quest/questparameter.etc", "etc/sptable.etc"} {
		g.Rules[key], err = catalog.ReadScript(b, key)
		check(err)
	}
	check(catalog.InstallAscension567(a, &w, &q, &g))
	d, err := catalog.LoadAscensionScene567(a)
	check(err)
	store, err := characters.Open(":memory:")
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.OpenWorld(ctx))
	check(store.EnableAscension567Quests(&q))
	r, err := store.Create(ctx, "Prelude", 0, make([]byte, 12))
	check(err)
	check(store.MarkTutorialComplete(ctx, r.ID, w.Source.Checksum))
	_, _, err = store.AddExperience(ctx, r.ID, "level", 114, g.Level)
	check(err)
	r.Level = 115
	origin := characters.Position{Town: 38, Area: 1, X: 561, Y: 234, Return: &characters.Position{Town: 38, Area: 0, X: 622, Y: 196}}
	check(store.SavePosition(ctx, r.ID, w.Source.Checksum, origin))
	town := &world.Session{Catalog: &w, Role: r, Position: origin, Store: store}
	starter := catalog.Starter{Source: q.Source, Professions: []catalog.Profession{{ID: 0, Job: "[fighter]"}}}
	qs := &quest.Session{Role: r, World: town, Store: store, Catalog: &q, Gameplay: &g, Starter: &starter}
	cmd := func(op, id uint16) []byte {
		p := make([]byte, 16)
		binary.LittleEndian.PutUint16(p, op)
		binary.LittleEndian.PutUint16(p[2:], id)
		if op == 34 {
			copy(p[4:], []byte{255, 255, 1, 0, 255, 255})
		}
		return p
	}
	change := func(to, area uint32) []byte {
		p := make([]byte, 32)
		binary.LittleEndian.PutUint32(p, to)
		binary.LittleEndian.PutUint32(p[4:], area)
		x, y, _ := w.Areas[catalog.AreaKey(to, area)].Ascension567Landing()
		binary.LittleEndian.PutUint16(p[8:], x)
		binary.LittleEndian.PutUint16(p[10:], y)
		binary.LittleEndian.PutUint32(p[13:], town.Position.Town)
		binary.LittleEndian.PutUint16(p[17:], uint16(town.Position.Area))
		return p
	}
	if _, e := ascensionTown567(town, 36, change(277, 0)); e == nil {
		t.Fatal("entered before introduction")
	}
	_, err = qs.Handle(31, cmd(31, 26606))
	check(err)
	if route == "native_exit_then_transition" {
		now := time.Date(2026, 12, 30, 17, 3, 16, 0, cnTime567)
		scene, err := prepareAscension567(d, qs)
		check(err)
		gate := make([]byte, 8)
		binary.LittleEndian.PutUint32(gate, 400002429)
		ps, err := scene.Handle(15, gate)
		check(err)
		if scene.Active || len(ps) != 2 || ps[0].ID != 15 || ps[1].ID != 27 {
			t.Fatal("scene began before C16")
		}
		sel := make([]byte, 32)
		copy(sel, gate)
		sel[9], sel[10] = 255, 255
		binary.LittleEndian.PutUint32(sel[16:], 26606)
		ps, err = scene.Handle(16, sel)
		check(err)
		if !scene.Active || len(ps) != 3 || ps[0].ID != 16 || ps[1].ID != 28 || ps[2].ID != 29 {
			t.Fatal("native selection failed")
		}
		var rcv ascensionExit567
		rcv.record(scene, qs, now)
		if rcv.session != nil {
			t.Fatal("unloaded scene armed")
		}
		_, err = scene.Handle(37, make([]byte, 16))
		check(err)
		rcv.record(scene, qs, now)
		_, err = normalReturnPackets(scene, town)
		check(err)
		req := cmd(33, 26606)
		move := make([]byte, 128)
		move[10], move[104] = 1, 4
		binary.LittleEndian.PutUint32(move[119:], 400002429)
		invalid := rcv
		if invalid.observe(qs, 33, req, now) {
			t.Fatal("retreat completed quest")
		}
		invalid = rcv
		invalid.observe(qs, 45, move, now)
		if invalid.observe(qs, 33, req, now.Add(4*time.Second)) {
			t.Fatal("stale receipt")
		}
		invalid = rcv
		invalid.observe(qs, 45, move[:119], now)
		if invalid.observe(qs, 33, req, now) {
			t.Fatal("partial transition")
		}
		invalid = rcv
		invalid.observe(qs, 45, move, now)
		if invalid.observe(&quest.Session{Role: r}, 33, req, now) {
			t.Fatal("cross-session receipt")
		}
		if rcv.observe(qs, 45, move, now.Add(34*time.Millisecond)) || !rcv.observe(qs, 33, req, now.Add(36*time.Millisecond)) ||
			rcv.observe(qs, 33, req, now.Add(37*time.Millisecond)) {
			t.Fatal("arrival order")
		}
		out, err := settleAscension567(qs)
		check(err)
		if len(out) == 0 || out[0].ID != 33 || qs.InDungeon {
			t.Fatal("terminal receipt not accepted")
		}
	} else {
		scene, starts, err := enterAscension567(d, qs)
		check(err)
		if len(starts) != 3 || starts[0].ID != 27 || starts[1].ID != 28 || starts[2].ID != 29 {
			t.Fatal("unexpected start packets")
		}
		_, err = normalReturnPackets(scene, town)
		check(err)
		if !ascensionRetry567(town, 36, change(277, 0), qs) {
			t.Fatal("interrupted introduction cannot resume")
		}
		qs.InDungeon = false
		scene, _, err = enterAscension567(d, qs)
		check(err)
		exit := make([]byte, 16)
		copy(exit, []byte{1, 2, 1})
		for i := 0; i < 3; i++ {
			if route == "native_C45_C33_C37_C45_C37_C39_C72" && i == 1 {
				if !ascensionMidScene567(scene, qs, cmd(33, 26606)) || ascensionMidScene567(scene, qs, cmd(33, 26607)) {
					t.Fatal("missing first transition acknowledgement")
				}
				ack := ascensionProgressAck567()
				if ack.ID != 33 || ack.Kind != 1 || len(ack.Body) != 7 || ack.Body[0] != 1 || binary.LittleEndian.Uint16(ack.Body[1:]) != 26606 {
					t.Fatal("invalid progress acknowledgement")
				}
				if active, err := qs.AscensionScenePending567(); !active || err != nil || town.Position != origin {
					t.Fatal("intermediate trigger committed or moved the character")
				}
			}
			if _, err = finishAscension567(scene, qs, cmd(33, 26606)); err == nil {
				t.Fatal("unloaded scene completed")
			}
			_, err = scene.Handle(37, make([]byte, 16))
			check(err)
			if _, e := ascensionResult567(scene, qs, exit); e == nil {
				t.Fatal("exit without final dummy retirement")
			}
			if i == 2 {
				break
			}
			if _, err = finishAscension567(scene, qs, cmd(33, 26606)); err == nil {
				t.Fatal("premature quest completion")
			}
			p := make([]byte, 128)
			p[10], p[104] = 1, 4
			_, err = scene.Handle(45, p)
			check(err)
		}
		for _, m := range scene.Room.Monsters {
			if m.Rank != 3 {
				continue
			}
			body := make([]byte, 64)
			binary.LittleEndian.PutUint32(body, uint32(4096+m.Row))
			ps, e := scene.Handle(39, body)
			check(e)
			if len(ps) != 2 || ps[0].ID != 39 || ps[1].ID != 38 || scene.Completed || len(scene.Drops) != 0 {
				t.Fatal("cinematic generated battle rewards")
			}
		}
		if route == "native_C45_C33_C37_C45_C37_C39_C72" {
			for _, bad := range [][]byte{nil, exit[:3], append([]byte{1, 1, 1}, exit[3:]...), append(exit[:15:15], 1)} {
				if _, e := ascensionResult567(scene, qs, bad); e == nil {
					t.Fatal("foreign result action")
				}
			}
			other := *qs
			other.Role.ID++
			if _, e := ascensionResult567(scene, &other, exit); e == nil {
				t.Fatal("wrong actor")
			}
			packets, e := ascensionReturn567(scene, qs, exit)
			check(e)
			if len(packets) < 5 || packets[0].ID != 72 || packets[0].Kind != 1 || string(packets[0].Body) != "\x01\x01\x02" ||
				packets[1].ID != 3 || packets[1].Kind != 0 || packets[2].ID != 23 || packets[3].ID != 24 || scene.Active {
				t.Fatal("wrong return sequence")
			}
			var done bool
			for _, p := range packets {
				if p.Kind == 1 && p.ID == 33 {
					t.Fatal("repeated progress ack")
				}
				done = done || p.Kind == 1 && p.ID == 34
			}
			if !done || qs.InDungeon {
				t.Fatal("missing quest completion at C72")
			}
			if _, e = ascensionReturn567(scene, qs, exit); e == nil {
				t.Fatal("second settlement")
			}
		} else {
			_, err = finishAscension567(scene, qs, cmd(33, 26606))
			check(err)
			_, err = normalReturnPackets(scene, town)
			check(err)
		}
	}
	if town.Position.Town != 277 || town.Position.Area != 1 {
		t.Fatal("wrong arrival")
	}
	for _, id := range []uint16{26607, 26608, 26609} {
		_, err = qs.Handle(31, cmd(31, id))
		check(err)
		if id == 26608 {
			_, err = ascensionTown567(town, 36, change(277, 0))
			check(err)
			_, err = ascensionTown567(town, 36, change(38, 1))
			check(err)
			if town.Position != origin {
				t.Fatal("Seria origin changed")
			}
			_, err = ascensionTown567(town, 36, change(277, 0))
			check(err)
			check(qs.SettlePosition())
		}
		_, err = qs.Handle(34, cmd(34, id))
		check(err)
		if id == 26608 {
			_, err = ascensionTown567(town, 36, change(277, 1))
			check(err)
		}
	}
	for _, want := range []bool{true, false} {
		sent, e := store.ClaimAscension567(ctx, r.ID, q.Source.Checksum)
		check(e)
		if sent != want {
			t.Fatal("account award not idempotent")
		}
	}
	_, err = ascensionTown567(town, 1418, nil)
	check(err)
	if town.Position != origin {
		t.Fatal("lost prior town")
	}
}
