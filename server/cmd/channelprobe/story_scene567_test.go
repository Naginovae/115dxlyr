package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestStory21029ActualScene(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires installed source catalog")
	}
	dir := filepath.Dir(path)
	a, e := pvf.OpenInspectionCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	if quest.ObjectiveSupported(qc.Quests[catalog.Story21029Quest]) {
		t.Fatal("scene enabled before source validation")
	}
	d, e := catalog.InstallStory21029(a, &qc)
	if e != nil {
		t.Fatal(e)
	}
	if !quest.ObjectiveSupported(qc.Quests[catalog.Story21029Quest]) {
		t.Fatal("source objective not enabled")
	}
	ctx := context.Background()
	hash := qc.Source.Checksum
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	w, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	st, e := characters.Open(filepath.Join(t.TempDir(), "story.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	for _, open := range []func(context.Context) error{st.OpenGameplay, st.OpenQuests, st.OpenWorld} {
		if e = open(ctx); e != nil {
			t.Fatal(e)
		}
	}
	opt := make([]byte, 12)
	opt[4] = 255
	opt[6] = 1
	role, e := st.Create(ctx, "StoryScene", 0, opt)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = st.AddExperience(ctx, role.ID, "fixture", g.ExperienceForLevel(22), g.Level); e != nil {
		t.Fatal(e)
	}
	role.Level = 22
	if e = st.MarkTutorialComplete(ctx, role.ID, hash); e != nil {
		t.Fatal(e)
	}
	town := &world.Session{Catalog: &w, Store: st, Role: role, Position: characters.Position{Town: 39, Area: 1}}
	qs := &quest.Session{EarlyStory567: true, Gameplay: &g, Starter: &starter, Catalog: &qc, Store: st, World: town, Role: role}
	var state story21029State
	if scene, _, e := state.tryStart(d, qs); scene != nil || e != nil {
		t.Fatal("unaccepted quest entered", e)
	}
	// Isolated fixture for the already-tested complete early chain to 3192.
	if e = st.AcceptQuest(ctx, role.ID, 3192, hash, 0); e != nil {
		t.Fatal(e)
	}
	if _, e = st.FinishQuest(ctx, role.ID, 3192, hash, catalog.QuestReward{}, g.Level); e != nil {
		t.Fatal(e)
	}
	req := func(op, id uint16, n int) []byte {
		b := make([]byte, n)
		binary.LittleEndian.PutUint16(b, op)
		binary.LittleEndian.PutUint16(b[2:], id)
		return b
	}
	accept := req(31, catalog.Story21029Quest, 4)
	confirm := req(33, catalog.Story21029Quest, 16)
	finish := append(req(34, catalog.Story21029Quest, 4), 255, 255, 1, 0, 255, 255)
	if _, e = qs.Handle(31, accept); e != nil {
		t.Fatal(e)
	}
	if _, e = qs.Handle(34, finish); e == nil {
		t.Fatal("finished before watching scene")
	}
	town.Position.Area = 0
	if scene, _, e := state.tryStart(d, qs); scene != nil || e != nil {
		t.Fatal("wrong area entered")
	}
	town.Position.Area = 1
	scene, pk, e := state.tryStart(d, qs)
	if e != nil || scene == nil || len(pk) < 3 || pk[0].ID != 27 {
		t.Fatalf("source scene entry %v %v", pk, e)
	}
	movie := make([]byte, 16)
	binary.LittleEndian.PutUint32(movie, catalog.Story21029Movie)
	if state.observe(qs, scene, movie) {
		t.Fatal("accepted callback before load")
	}
	if _, e = state.confirm(qs, scene, confirm); e == nil {
		t.Fatal("unobserved movie confirmed")
	}
	if pk, e = scene.Handle(37, make([]byte, 16)); e != nil || !scene.Loaded {
		t.Fatalf("load %v %v", pk, e)
	}
	wrong := append([]byte(nil), movie...)
	wrong[0]++
	if state.observe(qs, scene, wrong) {
		t.Fatal("wrong movie accepted")
	}
	if !state.observe(qs, scene, movie) {
		t.Fatal("actual movie callback failed")
	}
	state.leave(qs, scene)
	scene.Exit()
	qs.InDungeon = false
	invalid := append([]byte(nil), confirm...)
	invalid[8] = 1
	if _, e = state.confirm(qs, nil, invalid); e == nil {
		t.Fatal("wrong trigger accepted")
	}
	if pk, e := state.confirm(qs, nil, confirm); e != nil || len(pk) < 2 || pk[0].ID != 33 {
		t.Fatalf("actual returned-scene callback %v %v", pk, e)
	}
	if pk, e := state.confirm(qs, nil, confirm); e != nil || len(pk) < 2 || pk[0].ID != 33 {
		t.Fatalf("replayed progress acknowledgment %v %v", pk, e)
	}
	if _, e = qs.Handle(34, finish); e != nil {
		t.Fatal(e)
	}
	before, _ := st.TotalExperience(ctx, role.ID)
	if _, e = qs.Handle(34, finish); e != nil {
		t.Fatal(e)
	}
	after, _ := st.TotalExperience(ctx, role.ID)
	if before != after {
		t.Fatal("replayed reward")
	}
	q, e := st.Quests(ctx, role.ID, hash)
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Contains(qs.Available(q), uint32(3193)) {
		t.Fatal("actual successor 3193 missing")
	}
}
