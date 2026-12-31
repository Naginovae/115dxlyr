package main

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestDecember567ShopSnapshot(t *testing.T) {
	root := os.Getenv("DNF_TEST_ASCENSION_REPLAY_567")
	if root == "" {
		t.Skip("requires the post-scene offline account snapshot")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx := t.Context()
	data, err := os.ReadFile(filepath.Join(root, "december-after-scene.sqlite"))
	check(err)
	db := filepath.Join(t.TempDir(), "shop.sqlite")
	check(os.WriteFile(db, data, 0600))
	store, err := characters.Open(db)
	check(err)
	defer store.Close()
	check(store.OpenSeasonQuota567(ctx))
	roles, err := store.List(ctx)
	check(err)
	var role characters.Role
	for _, r := range roles {
		if r.ID == 3 {
			role = r
		}
	}
	base, err := pvf.OpenScriptCache(os.Getenv("DNF_TEST_SCRIPT_CACHE"))
	check(err)
	defer base.Close()
	base.SetPermanentItems(true)
	events, err := pvf.OpenInspectionCache(os.Getenv("DNF_TEST_567_CACHE"))
	check(err)
	defer events.Close()
	events.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(base)
	check(err)
	check(catalog.BindActivities567(events, &catalog.Gameplay{Items: map[uint32]catalog.Item{}}, tickets, map[uint32]catalog.Item{}))
	var shop championshipShopSession567
	req, err := hex.DecodeString("5e7c351d01000000588ad717db8ad7172400000000000000")
	check(err)
	clock := time.Date(2026, 12, 30, 17, 5, 43, 0, cnTime567)
	buy := func(seq uint16) {
		t.Helper()
		ok := false
		send := func(k byte, op uint16, p []byte) error {
			if k == 1 && op == 21 && len(p) > 0 {
				ok = p[0] == 1
			}
			return nil
		}
		if !shop.buy(store, role, tickets, req, seq, true, clock, send, func(m map[string]any) { t.Log(m) }) || !ok {
			t.Fatal("shop failed")
		}
	}
	start, err := store.Gold(ctx, role.ID)
	check(err)
	cash, err := store.StoredCera(ctx, role.ID)
	check(err)
	buy(42)
	buy(42)
	binary.LittleEndian.PutUint32(req[4:], 9)
	buy(43)
	binary.LittleEndian.PutUint32(req, 490044776)
	binary.LittleEndian.PutUint32(req[4:], 1)
	binary.LittleEndian.PutUint32(req[17:], 10)
	buy(44)
	buy(44)
	after, err := store.Gold(ctx, role.ID)
	check(err)
	cera, err := store.StoredCera(ctx, role.ID)
	check(err)
	items, err := store.Items(ctx, role.ID)
	check(err)
	var coupons, goods uint32
	for _, it := range items {
		switch it.Template {
		case catalog.ChampionshipTicket567:
			coupons += it.Quantity
		case 490044776:
			goods += it.Quantity
		}
	}
	if cash != cera || start-after != 1000000 || coupons != 0 || goods != 1 {
		t.Fatal("unexpected balance or inventory", start-after, coupons, goods)
	}
}
