package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestLegacy83_95OwnedRun567(t *testing.T) {
	f := os.Getenv("DNF_TEST_LEGACY83_95_CACHE")
	if f == "" {
		t.Skip("actual source required")
	}
	a, e := pvf.OpenScriptCache(f)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadLegacy83_95Rules567(a)
	if e != nil {
		t.Fatal(e)
	}
	st, id := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if e = st.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	role := Role{ID: id, Level: 115, Fame: 15950}
	const src = "fixture-source"
	if _, e = st.db.Exec("UPDATE characters SET level=115 WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "war", src, rules[83], 0, 0, now); e == nil {
		t.Fatal("under fame")
	}
	role.Fame = 100000
	if e = st.BeginLegacy83_95Run567(ctx, role, "war", src, rules[83], 0, 0, now); e == nil {
		t.Fatal("missing prereq")
	}
	for _, q := range []int{21019, 22599, 22600} {
		if _, e = st.db.Exec("INSERT INTO quests VALUES(?,?,?,?,?)", id, q, src, "completed", 0); e != nil {
			t.Fatal(e)
		}
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "war", src, rules[83], 0, 0, now); e != nil {
		t.Fatal(e)
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "war", src, rules[83], 0, 0, now); e != nil {
		t.Fatal(e)
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "war", src, rules[95], 0, 0, now); e == nil {
		t.Fatal("cross content replay")
	}
	if _, e = st.FreezeLegacyRewardRoot567(ctx, id, "war", rules[83], func(uint64) uint64 { return 0 }); e == nil {
		t.Fatal("reward before clear")
	}
	if _, e = st.ObserveLegacyFinalTarget567(ctx, id, "war", rules[83], 100007904, 109015353, now); e == nil {
		t.Fatal("empty result room treated as clear")
	}
	for i, p := range [][2]uint32{{100007882, 109015353}, {100007891, 109015103}, {100007900, 109014950}} {
		yes, e := st.ObserveLegacyFinalTarget567(ctx, id, "war", rules[83], p[0], p[1], now)
		if e != nil || yes != (i == 2) {
			t.Fatal(i, yes, e)
		}
	}
	if r, e := st.FreezeLegacyRewardRoot567(ctx, id, "war", rules[83], func(uint64) uint64 { return 0 }); e != nil || r != 10336301 {
		t.Fatal(r, e)
	}
	if r, e := st.FreezeLegacyRewardRoot567(ctx, id, "war", rules[83], func(n uint64) uint64 { return n - 1 }); e != nil || r != 10336301 {
		t.Fatal("reroll", r, e)
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "bd", src, rules[95], 2, 5, now); e != nil {
		t.Fatal(e)
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "bd", src, rules[95], 2, 5, now); e != nil {
		t.Fatal(e)
	}
	var used uint16
	if e = st.db.QueryRow("SELECT fatigue_used FROM characters WHERE id=?", id).Scan(&used); e != nil || used != 30 {
		t.Fatal("fatigue", used, e)
	}
	if _, e = st.ObserveLegacyFinalTarget567(ctx, id, "bd", rules[95], 100010756, 109016376, now); e == nil {
		t.Fatal("skip route")
	}
	seq := rules[95].Routes[5]
	for _, mid := range seq[:len(seq)-1] {
		if e = st.ObserveBoundaryRoomClear567(ctx, id, "bd", rules[95], mid, now); e != nil {
			t.Fatal(mid, e)
		}
	}
	if yes, e := st.ObserveLegacyFinalTarget567(ctx, id, "bd", rules[95], 100010756, 109016376, now); e != nil || !yes {
		t.Fatal(yes, e)
	}
	if r, e := st.FreezeLegacyRewardRoot567(ctx, id, "bd", rules[95], func(uint64) uint64 { return 0 }); e != nil || r != 10353474 {
		t.Fatal(r, e)
	}
	// Actual current weekly reward count 1, not old C# count 2.
	if e = st.BeginLegacy83_95Run567(ctx, role, "bd2", src, rules[95], 2, 0, now); e != nil {
		t.Fatal(e)
	}
	for _, mid := range rules[95].Routes[0][:11] {
		if e = st.ObserveBoundaryRoomClear567(ctx, id, "bd2", rules[95], mid, now); e != nil {
			t.Fatal(e)
		}
	}
	if yes, e := st.ObserveLegacyFinalTarget567(ctx, id, "bd2", rules[95], 100010756, 109016376, now); e != nil || !yes {
		t.Fatal(yes, e)
	}
	if r, e := st.FreezeLegacyRewardRoot567(ctx, id, "bd2", rules[95], func(uint64) uint64 { return 0 }); e != nil || r != 0 {
		t.Fatal("second weekly reward reservation", r, e)
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "bd3", src, rules[95], 2, 0, now); e != nil {
		t.Fatal(e)
	}
	if e = st.BeginLegacy83_95Run567(ctx, role, "bd4", src, rules[95], 2, 0, now); e == nil {
		t.Fatal("weekly fourth entry")
	}
}
