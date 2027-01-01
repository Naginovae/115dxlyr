package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
	"reflect"
	"testing"
	"time"
)

func TestNightmareNormalNoticeLogOnly567(t *testing.T) {
	store, role := soloStore(t)
	cn := time.FixedZone("CN", 8*3600)
	now := time.Date(2027, 1, 1, 4, 0, 0, 0, cn)
	rule := catalog.Conquest{Content: 32, CounterDungeon: 100004530, RotationStart: time.Date(2025, 5, 1, 6, 0, 0, 0, cn), Stages: []catalog.ConquestStage{{DungeonID: 100004530}, {DungeonID: 100004531}}, ActionPointKillMonster: 1000000, ActionPointTimePenalty: -1, ActionPointPotionPenalty: -15000, ActionPointDiePenalty: -50000}
	if got := rule.Route(now); len(got) != 1 || got[0].DungeonID != 100004531 {
		t.Fatal("expected real December rotation", got)
	}
	const run = "nightmare-notice-test"
	if _, e := store.ChargeConquestEntry(t.Context(), role.ID, run, characters.ConquestAdmission{Content: 32, CounterDungeon: 100004530}, now); e != nil {
		t.Fatal(e)
	}
	attempt, e := store.BeginNightmareAttempt(t.Context(), role.ID, run, 100004531, now)
	if e != nil {
		t.Fatal(e)
	}
	course := &conquestCourse{rule: rule, nightmareNative: true}
	town := &world.Session{Role: role, Store: store, Transient: true}
	c := conquestClient{role: &role, course: course, town: town, key: 1}
	s := conquestSession{phase: conquestCleared, course: course, owner: role.ID, paid: true, run: run, nightmareAttempt: attempt, route: rule.Route(now), view: gamewire.ConquestState{Content: 32, TimeMS: 7780, Rotation: uint32(rule.RotationIndex(now))}, start: now, scene: &tutorial.Session{Role: role.ID, RaidRoomCleared: true, Dungeon: catalog.Dungeon{ID: 100004531}}}
	if e = s.settle(c); e != nil {
		t.Fatal(e)
	}
	want, e := gamewire.ConquestRewardPackets(uint16(role.ID), 7780, nil)
	if e != nil || !reflect.DeepEqual(s.result, want) {
		t.Fatal("unexpected result packets, including chat notice", s.result, e)
	}
	if s.view.KillScore != 1000000 || s.view.TimePenalty != -778 || s.view.PotionPenalty != 0 || s.view.DiePenalty != 0 {
		t.Fatal("score changed", s.view)
	}
	rows, e := store.NightmareKnownScores(t.Context(), "M:2026-12", 100004531)
	if e != nil || len(rows) != 1 || rows[0].KnownScore() != 999222 {
		t.Fatal("known score not persisted", rows, e)
	}
	// Same native N2698 as town score; no N488 chat notice or extra packet.
	at := now.Add(8 * time.Second)
	got, e := s.handle(at, c, 2315, make([]byte, 8))
	if e != nil {
		t.Fatal(e)
	}
	expected, e := nightmareTownScore567(store, role.ID, rule, at)
	if e != nil {
		t.Fatal(e)
	}
	if len(got) != 1 || got[0].Kind != expected.Kind || got[0].ID != expected.ID || !reflect.DeepEqual(got[0].Body, expected.Body) {
		t.Fatal("query differs from native known score packet", got, expected)
	}
	// A real entry/invalid context error remains visible to the caller.
	c.blocked = true
	if _, e = s.handle(at, c, 2315, make([]byte, 8)); e == nil {
		t.Fatal("actual blocked context swallowed")
	}
}
