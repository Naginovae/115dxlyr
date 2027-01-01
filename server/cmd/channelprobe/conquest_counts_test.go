package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"testing"
	"time"
)

func TestConquestPanelEntrySettlementAndWeek(t *testing.T) {
	courses, _, _ := conquestTestDirectory(t)
	store, r := soloStore(t)
	now := time.Date(2026, 12, 30, 21, 59, 59, 0, time.UTC)
	ctx := t.Context()
	check := func(id int64, when time.Time, spent bool, rewards byte) {
		t.Helper()
		p, err := courses.panel(ctx, store, id, when)
		if err != nil || len(p.rows) != 8 || len(p.packets) != 9 || p.owner != id || !p.until.After(when) {
			t.Fatal(p, err)
		}
		expected := map[uint32]bool{100004137: true, 100004131: true, 100004134: true, 100004520: true, 100004521: true, 100005013: true, 100003630: true, 100005214: true}
		for _, row := range p.rows {
			left := byte(1)
			if spent && (row.Dungeon == 100004520 || row.Dungeon == 100004521) {
				left = 0
			}
			if !expected[row.Dungeon] || row.Left != left || row.Used != 1-left || row.Rewards != rewards {
				t.Fatalf("panel %+v, expected remaining %d rewards %d", p.rows, left, rewards)
			}
			delete(expected, row.Dungeon)
		}
	}
	check(r.ID, now, false, 2)
	a := characters.ConquestAdmission{Content: 31, CounterDungeon: 100004520, WeeklyEntries: 1, WeeklyRewards: 1, Fatigue: 30}
	if _, err := store.ChargeConquestEntry(ctx, r.ID, "panel", a, now); err != nil {
		t.Fatal(err)
	}
	check(r.ID, now, true, 2)
	if _, _, err := store.SettleConquest(ctx, r.ID, "panel", []characters.MailAttachment{{Template: 10362432, Kind: "[material]", Count: 1}}); err != nil {
		t.Fatal(err)
	}
	check(r.ID, now, true, 1)
	other, err := store.Create(ctx, "Other", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	check(other.ID, now, false, 2)
	check(r.ID, now.Add(time.Second), false, 2)
}

func TestConquestPanelEmberIndependentWeek(t *testing.T) {
	courses, _, _ := conquestTestDirectory(t)
	rules := &catalog.EmberRules567{Weekly: 3, Routes: []catalog.EmberRoute567{{Weight: 1, Dungeons: []uint32{100005302, 100005303, 100005304, 100005305}}}}
	courses[uint32(catalog.Ember567Channel)] = emberCourse567(rules)
	store, r := soloStore(t)
	now := time.Date(2026, 12, 30, 21, 59, 59, 0, time.UTC)
	ctx := t.Context()
	check := func(role int64, when time.Time, left, rewards byte) {
		t.Helper()
		p, err := courses.panel(ctx, store, role, when)
		if err != nil || len(p.rows) != 9 || len(p.packets) != 10 {
			t.Fatal(p, err)
		}
		for _, row := range p.rows {
			if row.Dungeon == catalog.Ember567Counter {
				if row.Left != left || row.Used != 3-left || row.Rewards != left {
					t.Fatal(row)
				}
			} else if row.Rewards != rewards {
				t.Fatal(row)
			}
		}
	}
	check(r.ID, now, 3, 2)
	if _, err := store.BeginEmber567(ctx, r.ID, "ember", rules, now); err != nil {
		t.Fatal(err)
	}
	check(r.ID, now, 2, 2)
	a := characters.ConquestAdmission{Content: 31, CounterDungeon: 100004520, WeeklyEntries: 1, WeeklyRewards: 1, Fatigue: 30}
	if _, err := store.ChargeConquestEntry(ctx, r.ID, "ordinary", a, now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SettleConquest(ctx, r.ID, "ordinary", []characters.MailAttachment{{Template: 10362432, Kind: "[material]", Count: 1}}); err != nil {
		t.Fatal(err)
	}
	check(r.ID, now, 2, 1)
	other, err := store.Create(ctx, "Other", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	check(other.ID, now, 3, 2)
	check(r.ID, now.Add(time.Second), 3, 2)
}
