package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
	"time"
)

func TestNightmareTownScore567(t *testing.T) {
	store, role := soloStore(t)
	ctx := t.Context()
	cn := time.FixedZone("CN", 8*3600)
	rule := catalog.Conquest{Content: 32, RotationStart: time.Date(2025, 5, 1, 6, 0, 0, 0, cn), Stages: []catalog.ConquestStage{{DungeonID: 100004530}, {DungeonID: 100004531}}, ActionPointKillMonster: 1000000, ActionPointTimePenalty: -1, ActionPointPotionPenalty: -15000, ActionPointDiePenalty: -50000}
	dec := func(id int64, at time.Time, want [6]int32) {
		t.Helper()
		p, e := nightmareTownScore567(store, id, rule, at)
		if e != nil {
			t.Fatal(e)
		}
		if p.Kind != 0 || p.ID != 2698 || len(p.Body) != 24 {
			t.Fatalf("invalid native score packet %+v", p)
		}
		var got [6]int32
		for i := range got {
			got[i] = int32(binary.LittleEndian.Uint32(p.Body[i*4:]))
		}
		if got != want {
			t.Fatalf("score %v want %v", got, want)
		}
	}
	last := time.Date(2027, 1, 1, 5, 59, 59, 0, cn)
	next := last.Add(time.Second)
	dec(role.ID, last, [6]int32{1, 0, 0, 0, 0, 0})
	dec(role.ID, next, [6]int32{})
	// Source-backed actual-score settlement in the isolated store only.
	at := last.Add(-time.Hour)
	if _, e := store.ChargeConquestEntry(ctx, role.ID, "known-nightmare", characters.ConquestAdmission{Content: 32, CounterDungeon: 100004530}, at); e != nil {
		t.Fatal(e)
	}
	a, e := store.BeginNightmareAttempt(ctx, role.ID, "known-nightmare", 100004531, at)
	if e != nil {
		t.Fatal(e)
	}
	item, e := store.GrantBagItem(ctx, role.ID, "nightmare-town-test-potion", 2000, 1, 100, "[waste]")
	if e != nil {
		t.Fatal(e)
	}
	use := characters.NightmareRecoveryUse{Run: "known-nightmare", Attempt: a, Receipt: "potion"}
	if _, e = store.ConsumeStackable(ctx, role.ID, item.Slot, 2000, use); e != nil {
		t.Fatal(e)
	}
	if _, e = store.SettleNightmareKnown(ctx, role.ID, use, rule, 100004531, 1, 7780, -50000, at.Add(7780*time.Millisecond)); e != nil {
		t.Fatal(e)
	}
	dec(role.ID, last, [6]int32{1, 1000000, -778, 0, -15000, -50000})
	dec(role.ID, next, [6]int32{})
	other, e := store.Create(ctx, "NightmareOther", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	dec(other.ID, last, [6]int32{1, 0, 0, 0, 0, 0})
}
