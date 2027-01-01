package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestOathXP507(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		path = filepath.Join("..", "..", "catalogs", "cn-permanent", "scripts-conquest.db")
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("requires CN season tables")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	cache, err := pvf.OpenScriptCache(path)
	check(err)
	defer cache.Close()
	cache.SetPermanentItems(true)
	season, err := catalog.LoadOathSeason567(cache)
	check(err)
	tickets, err := catalog.ImportUpgradeTicketCatalog(cache)
	check(err)
	if season.MaximumXP() != 198564000 || season.Level(115, 4999) != 1 || season.Level(115, 5000) != 2 || season.Level(115, 10500) != 3 ||
		season.Level(115, season.MaximumXP()) != 120 || season.Level(114, 10000) != 0 {
		t.Fatal("incorrect season bands")
	}
	for id, want := range map[uint32]uint32{490043425: 10000, 490043176: 10000, 490043177: 5000, 490043347: 30000, 490043348: 100000, 490043005: 90000, 490043006: 5000} {
		def, ok := tickets.StackableDef(id)
		_, got := season.ItemExperience(def, 115)
		if !ok || got != want {
			t.Fatalf("template %d lookup %v gain %d want %d", id, ok, got, want)
		}
	}
	temp := filepath.Join(t.TempDir(), "oath.sqlite")
	store, err := characters.Open(temp)
	check(err)
	defer func() { store.Close() }()
	check(store.OpenGameplay(ctx))
	check(store.OpenQuests(ctx))
	role, err := store.Create(ctx, "OathXP", 0, make([]byte, 12))
	check(err)
	// Windows test hooks set journal mode on every new SQLite connection.
	// Finish each fixture edit before reopening the gameplay store.
	edit := func(query string, args ...any) {
		t.Helper()
		check(store.Close())
		db, e := sql.Open("sqlite", temp)
		check(e)
		_, e = db.Exec(query, args...)
		check(db.Close())
		check(e)
		store, e = characters.Open(temp)
		check(e)
		check(store.OpenGameplay(ctx))
	}
	// Construct the pre-update table, then ensure the migration retains its
	// original ETC experience source and counters rather than resetting anything.
	edit("CREATE TABLE account_oath_xp567(account TEXT NOT NULL, season INTEGER NOT NULL, source INTEGER NOT NULL, total INTEGER NOT NULL, week INTEGER NOT NULL, uses INTEGER NOT NULL, weekly INTEGER NOT NULL, PRIMARY KEY(account,season,source))")
	edit("INSERT INTO account_oath_xp567 VALUES('local-stage1',1,400002339,10000,0,1,10000)")
	migrated, err := store.OathProgress567(ctx, time.Now())
	check(err)
	if migrated.XP != 10000 {
		t.Fatalf("old table data lost %v", migrated)
	}
	edit("DELETE FROM account_oath_xp567")
	item, err := store.GrantBagItem(ctx, role.ID, "test-oath", 490043425, 2, 100, "[etc]")
	check(err)
	req := make([]byte, 80)
	binary.LittleEndian.PutUint16(req, item.Slot)
	binary.LittleEndian.PutUint32(req[7:], 395)
	req[63] = 1
	use := func(town bool) ([]gamewire.RaidPacket, error) {
		return useOathXP507(store, role, season, tickets, req, town)
	}
	assertState := func(count, xp uint32) {
		t.Helper()
		a, e := store.Items(ctx, role.ID)
		check(e)
		it, _ := findSlotItem(a, 0, item.Slot)
		state, e := store.OathProgress567(ctx, time.Now())
		check(e)
		if it.Quantity != count || state.XP != xp {
			t.Fatalf("item=%v state=%v want %d/%d", it, state, count, xp)
		}
	}
	role.Level = 115
	if _, err := use(true); err == nil {
		t.Fatal("trusted session level over stored level")
	}
	edit("UPDATE characters SET level=115 WHERE id=?", role.ID)
	if _, err := use(false); err == nil {
		t.Fatal("accepted outside town")
	}
	for _, i := range []int{0, 2, 4, 7, 11, 63, 79} {
		req[i] ^= 1
		if _, err := use(true); err == nil {
			t.Fatalf("accepted malformed request %d", i)
		}
		req[i] ^= 1
	}
	assertState(2, 0)
	edit("CREATE TRIGGER abort_oath BEFORE INSERT ON account_oath_xp567 BEGIN SELECT RAISE(ABORT,'test'); END")
	if _, err := use(true); err == nil {
		t.Fatal("credited despite failed write")
	}
	assertState(2, 0)
	edit("DROP TRIGGER abort_oath")
	got, err := use(true)
	check(err)
	assertState(1, 10000)
	if len(got) != 4 || got[0].ID != 507 || got[0].Body[0] != 1 || got[0].Body[8] != 1 || got[1].ID != 13 || got[2].ID != 2852 || got[3].ID != 2798 {
		t.Fatal("wrong responses")
	}
	week := got[3].Body
	if len(week) != 40 {
		t.Fatal(len(week))
	}
	for i, v := range []uint32{1, 0, 400002339, 6, 1, 10000, 0, 0, 10000, 0} {
		if binary.LittleEndian.Uint32(week[i*4:]) != v {
			t.Fatalf("weekly word %d in %x", i, week)
		}
	}
	store.Close()
	store, err = characters.Open(temp)
	check(err)
	check(store.OpenGameplay(ctx))
	entry, err := storedOathEntry567(store, season, 115)
	check(err)
	if len(entry) != 2 || !bytes.Equal(entry[1].Body, week) {
		t.Fatal("lost XP after reopening")
	}
	actor, err := gamewire.UserInfoBasic565WithEquipment(uint16(role.ID), role.Name, 0, 0, 115, nil)
	check(err)
	actor, err = withStoredOath567(store, actor, season)
	check(err)
	off, err := gamewire.ActorEmblemOffset567(actor)
	check(err)
	if binary.LittleEndian.Uint32(actor[off-4:]) != 2 {
		t.Fatal("missing level on actor")
	}
	next, err := store.OathProgress567(ctx, time.Now().Add(7*24*time.Hour))
	check(err)
	if len(next.Week) != 0 || next.XP != 10000 {
		t.Fatal("weekly reset lost lifetime XP")
	}
	got, err = use(true)
	check(err)
	assertState(0, 20000)
	if binary.LittleEndian.Uint32(got[3].Body[16:]) != 2 {
		t.Fatal("uses not accumulated")
	}
	if _, err := use(true); err == nil {
		t.Fatal("spent empty slot")
	}
	_, err = store.GrantBagItem(ctx, role.ID, "test-limit", 490043425, 2, 100, "[etc]")
	check(err)
	edit("UPDATE account_oath_xp567 SET total=?", season.MaximumXP()-2)
	var replay oathXPReplay567
	_, err = replay.handle(store, role, season, tickets, req, true, 11)
	check(err)
	assertState(1, season.MaximumXP()+9998)
	_, err = replay.handle(store, role, season, tickets, req, true, 11)
	check(err)
	assertState(1, season.MaximumXP()+9998)
	_, err = replay.handle(store, role, season, tickets, req, true, 12)
	check(err)
	assertState(0, season.MaximumXP()+19998)
	_, err = replay.handle(store, role, season, tickets, req, true, 12)
	check(err)
	assertState(0, season.MaximumXP()+19998)
	_, err = replay.handle(store, role, season, tickets, req, true, 11)
	check(err)
	assertState(0, season.MaximumXP()+19998)
	if season.Level(115, season.MaximumXP()+19998) != 120 {
		t.Fatal("exceeded level chart")
	}
	_, err = store.GrantBagItem(ctx, role.ID, "overflow", 490043425, 1, 100, "[etc]")
	check(err)
	edit("UPDATE account_oath_xp567 SET total=?", uint32(0xffffffff)-1)
	if _, err = use(true); err == nil {
		t.Fatal("overflow accepted")
	}
	assertState(1, uint32(0xffffffff)-1)
	// A limited source still respects its level cap and documented penalty.
	normal, err := store.GrantBagItem(ctx, role.ID, "normal", 10419312, 3, 100, "[etc]")
	check(err)
	binary.LittleEndian.PutUint16(req, normal.Slot)
	if _, err = use(true); err == nil {
		t.Fatal("limited item spent at full season")
	}
	edit("UPDATE account_oath_xp567 SET total=?", season.MaximumXP()-2)
	_, err = use(true)
	check(err)
	state, err := store.OathProgress567(ctx, time.Now())
	check(err)
	if state.XP != season.MaximumXP() {
		t.Fatalf("limited item failed to clamp: %v", state)
	}
	if !containsNormalSource(state.Week, 2, 1) {
		t.Fatalf("limited source not encoded: %v", state)
	}
	if _, err = use(true); err == nil {
		t.Fatal("limited item spent when full")
	}
	edit("UPDATE account_oath_xp567 SET total=weekly WHERE source_type=6")
	edit("UPDATE account_oath_xp567 SET total=280897,weekly=280897 WHERE source_type=1")
	before, err := store.OathProgress567(ctx, time.Now())
	check(err)
	got, err = use(true)
	check(err)
	after, err := store.OathProgress567(ctx, time.Now())
	check(err)
	if after.XP-before.XP != 252 {
		t.Fatalf("penalty not applied: %d", after.XP-before.XP)
	}
	if !containsNormalSource(after.Week, 281149, 2) {
		t.Fatalf("bad source counter %v", after)
	}
	items, err := store.Items(ctx, role.ID)
	check(err)
	normalLeft, _ := findSlotItem(items, 0, normal.Slot)
	if normalLeft.Quantity != 1 {
		t.Fatalf("limited consumption %d", normalLeft.Quantity)
	}

}

func containsNormalSource(rows []characters.OathWeek567, xp, count uint32) bool {
	for _, r := range rows {
		if r.Source == 100005254 && r.SourceType == 1 && r.XP == xp && r.Count == count {
			return true
		}
	}
	return false
}

func TestOathExperienceRules567(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires CN season tables")
	}
	cache, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	season, err := catalog.LoadOathSeason567(cache)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		id, xp, typ uint32
		uncapped    bool
	}{{490043425, 10000, 6, true}, {490043176, 10000, 6, true}, {490039819, 10000, 6, true}, {490043856, 50000, 6, true}, {490044184, 3000, 6, true}, {490044186, 24000, 6, true}, {10419312, 504, 1, false}, {10419313, 500, 2, false}, {10419540, 2000, 5, false}, {10414836, 1, 3, false}} {
		r := season.ExperienceRule(v.id, 115)
		if r.XP != v.xp || r.SourceType != v.typ || r.Uncapped() != v.uncapped {
			t.Fatalf("%d %+v", v.id, r)
		}
	}
	r := season.ExperienceRule(10419312, 115)
	for weekly, want := range map[uint64]uint32{0: 504, 280896: 504, 280897: 252, 345408: 252, 345409: 100, 372288: 100, 372289: 5} {
		if r.Gain(weekly) != want {
			t.Fatalf("weekly %d -> %d want %d", weekly, r.Gain(weekly), want)
		}
	}
	if season.ExperienceRule(490043425, 115).Gain(100000000) != 10000 {
		t.Fatal("event weekly cap")
	}
}
