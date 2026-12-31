package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/world"
)

func TestMainStoryConfirmationGuard(t *testing.T) {
	if !isStorySkipCommand(1, 1422) || !isStorySkipCommand(1, 2279) || isStorySkipCommand(0, 2279) || isStorySkipCommand(1, 2278) {
		t.Fatal("incorrect CN story skip dispatch")
	}
	now := time.Now()
	q := &quest.Session{Store: &characters.Store{}, Role: characters.Role{ID: 9}}
	for _, tc := range []struct {
		cmd    uint16
		id     int64
		expiry time.Time
		body   []byte
		town   bool
	}{
		{2278, 9, now.Add(time.Minute), nil, true},
		{2279, 0, time.Time{}, nil, true},
		{2279, 8, now.Add(time.Minute), nil, true},
		{2279, 9, now, nil, true},
		{2279, 9, now.Add(time.Minute), []byte{0}, true},
		{2279, 9, now.Add(time.Minute), []byte{0, 0, 0, 0, 0, 0, 0, 1}, true},
		{2279, 9, now.Add(time.Minute), nil, false},
		{1422, 9, now.Add(time.Minute), []byte{1, 0, 0, 0, 0, 0, 0, 0}, true},
		{1422, 9, now.Add(time.Minute), nil, true},
		{1422, 9, now.Add(time.Minute), make([]byte, 8), false},
	} {
		g := storySkipGate{role: tc.id, until: tc.expiry}
		if packets, ids, err := g.handle(now, q, tc.town, tc.cmd, tc.body); err == nil || len(packets)+len(ids) != 0 || g != (storySkipGate{}) {
			t.Fatalf("invalid request accepted or left pending: %+v", tc)
		}
	}
}

func TestMainStoryToRaidCN(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_MAIN_STORY_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("set CN 115 pre-skip checkpoint and matching catalogs")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	raw, e := os.ReadFile(save)
	check(e)
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	check(os.WriteFile(path, raw, 0600))
	store, e := characters.Open(path)
	check(e)
	defer store.Close()
	roles, e := store.List(ctx)
	check(e)
	i := slices.IndexFunc(roles, func(r characters.Role) bool { return r.Level == 115 && r.Profession == 11 })
	if i < 0 {
		t.Fatal("expected level 115 checkpoint")
	}
	r := roles[i]
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(e)
	source := qc.Source.Checksum
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(e)
	gp, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(e)
	wc, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(e)
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	check(e)
	defer a.Close()
	table, e := world.LoadChannelTownTable(a, &wc)
	check(e)
	cfg, e := channel.Load("../../configs/channel.json")
	check(e)
	cfg, e = cfg.WithScriptFixture("../../../launcher/fixtures/script-v5-17gid-cn.bin")
	check(e)
	cfg, e = cfg.WithDirectoryFixtures("../../fixtures/local-2-33", 0)
	check(e)
	_, raids, e := withLocalRaids(cfg, table, &wc, &qc)
	check(e)
	if !raids.enabled(82) {
		t.Fatal("Bakal absent")
	}
	if _, e = raids.landing(ctx, store, r, true, 82); e == nil {
		t.Fatal("missing unlock accepted")
	}
	before, e := store.Quests(ctx, r.ID, source)
	check(e)
	origin, e := store.LoadPosition(ctx, r.ID, source, characters.Position{})
	check(e)
	q := &quest.Session{Store: store, Role: r, Catalog: &qc, Starter: &starter, Gameplay: &gp}
	now := time.Now()
	var g storySkipGate
	packets, ids, e := g.handle(now, q, true, 1422, make([]byte, 8))
	check(e)
	if len(ids) != 0 || len(packets) != 1 || packets[0].Kind != 1 || packets[0].ID != 1422 || !bytes.Equal(packets[0].Body, []byte{1, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatal("unexpected preview ACK")
	}
	after, e := store.Quests(ctx, r.ID, source)
	check(e)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("preview changed save")
	}
	packets, ids, e = g.handle(now.Add(34*time.Millisecond), q, true, 2279, nil)
	check(e)
	after, e = store.Quests(ctx, r.ID, source)
	check(e)
	if r.Level != q.Role.Level || !slices.Contains(ids, 21019) || len(packets) != 4 || packets[0].ID != 342 ||
		packets[1].ID != 291 || packets[2].ID != 21 || packets[3].ID != 12 || !bytes.Equal(packets[0].Body, gamewire.CompletedQuests(after)) ||
		!bytes.Equal(packets[1].Body, gamewire.QuestTriggers(after)) || !bytes.Equal(packets[2].Body, gamewire.AvailableQuests(r.Level, q.Available(after))) {
		t.Fatal("inconsistent skip state")
	}
	if _, _, e = g.handle(now.Add(time.Second), q, true, 2279, nil); e == nil {
		t.Fatal("accepted replay")
	}
	dest, e := raids.landing(ctx, store, r, true, 82)
	check(e)
	if !raids.allowTown(82, dest.Town) || raids.allowTown(22, dest.Town) || dest.Town != 152 || dest.Area != 0 {
		t.Fatal("wrong channel gate")
	}
	lobby := world.Session{Catalog: &wc, Store: store, Role: r, Position: dest, Transient: true}
	report := gamewire.AreaChange{Town: dest.Town, Area: dest.Area, PreviousTown: dest.Town, PreviousArea: uint16(dest.Area), X: dest.X, Y: dest.Y, Flag: 1}
	if !raids.arrivalReport(82, dest, report) || raids.arrivalReport(22, dest, report) {
		t.Fatal("raid arrival misrouted")
	}
	for _, mutate := range []func(*gamewire.AreaChange){
		func(v *gamewire.AreaChange) { v.PreviousTown++ },
		func(v *gamewire.AreaChange) { v.PreviousArea++ },
		func(v *gamewire.AreaChange) { v.Area++ },
		func(v *gamewire.AreaChange) { v.X++ },
		func(v *gamewire.AreaChange) { v.Flag = 5 },
	} {
		bad := report
		mutate(&bad)
		if raids.arrivalReport(82, dest, bad) {
			t.Fatal("ordinary move treated as an arrival")
		}
	}
	roster, e := characters.ListWithChannelUnlocks([]characters.Role{r}, map[int64]characters.ChannelUnlocks{r.ID: rosterChannelUnlocks(table, after)})
	check(e)
	if roster[len(roster)-10-93+43] != 1 {
		t.Fatal("Bakal did not unlock in roster")
	}
	walk := wc.Areas[catalog.AreaKey(dest.Town, 1)].Walkable[0]
	p := make([]byte, 32)
	le := binary.LittleEndian
	le.PutUint32(p, dest.Town)
	le.PutUint32(p[4:], 1)
	le.PutUint16(p[8:], uint16(walk[0]+walk[2]/2))
	le.PutUint16(p[10:], uint16(walk[1]+walk[3]/2))
	le.PutUint32(p[13:], dest.Town)
	_, e = lobby.Handle(36, p)
	check(e)
	if lobby.Position.Area != 1 || lobby.Position.Town != 152 {
		t.Fatal("did not reach waiting room")
	}
	_, e = lobby.Handle(35, append(bytes.Clone(p[8:12]), 0, 0, 0, 0))
	check(e)
	saved, e := store.LoadPosition(ctx, r.ID, source, characters.Position{})
	check(e)
	if !reflect.DeepEqual(saved, origin) {
		t.Fatal("raid movement replaced ordinary town")
	}
	normal := world.Session{Store: store, Catalog: &wc, Position: saved, Role: r}
	home, e := normal.ReloginPosition()
	check(e)
	if !raids.allowTown(22, home.Town) {
		t.Fatal("returned to raid")
	}
	t.Logf("added=%d, completed body=%d bytes, available raids=%v, Bakal %d/0 -> %d/1 -> normal %d/%d", len(ids), len(packets[0].Body), raids.types, dest.Town, dest.Town, home.Town, home.Area)
}
