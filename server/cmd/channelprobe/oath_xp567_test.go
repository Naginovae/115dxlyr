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
	_, err = use(true)
	check(err)
	assertState(1, season.MaximumXP())
	if _, err := use(true); err == nil {
		t.Fatal("consumed at max level")
	}
	assertState(1, season.MaximumXP())
}
