package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestOdysseyShop567Session(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		cache = filepath.Join("..", "..", "catalogs", "cn-permanent", "scripts-conquest.db")
		if _, err := os.Stat(cache); os.IsNotExist(err) {
			t.Skip("requires CN script cache")
		}
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(cache)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	all, err := catalog.LoadShops(filepath.Join(filepath.Dir(cache), "shops.json"), a.Snapshot().Checksum)
	check(err)
	shop, err := catalog.LoadOdysseyShop567(a, all)
	check(err)
	store, _ := cnMailboxFixture(t)
	check(store.OpenOdyssey567(ctx))
	r, err := store.Create(ctx, "OdyWire", 16, []byte{0, 0, 0, 0, 255, 0, 1, 0, 2, 0, 0, 0})
	check(err)
	_, err = store.Cera(ctx, r.ID, 7000)
	check(err)
	_, err = store.CollectGold(ctx, r.ID, "start", 123)
	check(err)
	_, err = store.GrantBagItem(ctx, r.ID, "coins", catalog.OdysseyGold567, 20, 0, "[unlimited waste]")
	check(err)
	_, err = store.GrantBagItem(ctx, r.ID, "potions", 10418028, 8, 0, "[waste]")
	check(err)
	var session odysseyShopSession567
	le := binary.LittleEndian
	packets := map[uint16][]byte{}
	var record map[string]any
	send := func(kind byte, id uint16, body []byte) error {
		if (id == 21 || id == 707) != (kind == 1) {
			t.Fatal("packet kind", id, kind)
		}
		packets[id] = body
		return nil
	}
	event := func(e map[string]any) { record = e }
	buy := func(seq uint16, slot, id, count uint32, inTown, want bool) {
		t.Helper()
		clear(packets)
		req := make([]byte, 24)
		le.PutUint32(req, id)
		le.PutUint32(req[4:], count)
		le.PutUint32(req[8:], catalog.OdysseyShopID567)
		req[16] = 4 // open from the currency item
		le.PutUint32(req[17:], slot)
		if !isOdysseyShop567(req) || !session.buy(store, r, shop, req, seq, inTown, send, event) || len(packets[21]) == 0 || (packets[21][0] == 1) != want {
			t.Fatal("unexpected shop response", seq, record)
		}
		if want {
			ack := packets[21]
			if len(ack) != 240 || le.Uint32(ack[1:]) != 123 || le.Uint32(ack[13:]) != 7000 || len(packets[13]) == 0 {
				t.Fatal("wallet or inventory not refreshed", seq, record)
			}
		} else if len(packets[12]) == 0 || len(packets[13]) != 0 {
			t.Fatal("missing rejection or unexpected bag update", seq)
		}
	}
	buy(1, 10, 10418028, 2, false, false)
	buy(2, 10, 10418028, 2, true, true)
	ack := bytes.Clone(packets[21])
	if n := le.Uint32(ack[27:]); n != 6 {
		t.Fatal("expected 2 groups of 3", n)
	}
	buy(2, 10, 10418028, 2, true, true)
	if record["replayed"] != true || !bytes.Equal(ack, packets[21]) {
		t.Fatal("replayed a second debit")
	}
	buy(2, 10, 10418028, 1, true, false)
	buy(3, 5, catalog.OdysseyStamina567, 3, true, true)
	n := packets[1569]
	if len(n) != 36 || le.Uint32(n) != 1 || le.Uint32(n[4:]) != catalog.OdysseyStamina567 || le.Uint32(n[8:]) != 3 || le.Uint32(n[12:]) != 0 {
		t.Fatal("quota packet", n)
	}
	buy(4, 5, catalog.OdysseyStamina567, 1, true, false)
	if !isOdysseyShopQuery567(catalog.OdysseyShopNPC567) || !odysseyCounts567(store, r.ID, send, event) || !bytes.Equal(packets[707], append([]byte{1}, n...)) {
		t.Fatal("wrong quota response", packets[707])
	}
	items, err := store.Items(ctx, r.ID)
	check(err)
	totals := map[uint32]uint32{}
	for _, it := range items {
		totals[it.Template] += it.Quantity
	}
	if totals[catalog.OdysseyGold567] != 3 || totals[10418028] != 14 || totals[catalog.OdysseyStamina567] != 3 {
		t.Fatal("unexpected inventory", totals)
	}
	// Exchange a fresh box for a refund jar, then actually open the jar.
	// Its [need material] was charged by C21 and must not be charged again.
	_, err = store.GrantBagItem(ctx, r.ID, "silver", catalog.OdysseySilver567, 60, 0, "[unlimited waste]")
	check(err)
	buy(5, 0, 10417797, 1, true, true)
	buy(6, 13, 10419351, 1, true, true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	eq, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	payload := make([]byte, 8)
	le.PutUint16(payload, le.Uint16(packets[21][21:]))
	payload[2] = 1
	_, _, err = openOdysseyBox(store, r, 10419351, payload, tickets, eq, true)
	check(err)
	if _, _, err = openOdysseyBox(store, r, 10419351, payload, tickets, eq, true); err == nil {
		t.Fatal("refunded the same box twice")
	}
	items, err = store.Items(ctx, r.ID)
	check(err)
	clear(totals)
	for _, it := range items {
		totals[it.Template] += it.Quantity
	}
	if totals[catalog.OdysseySilver567] != 60 || totals[10417797] != 0 || totals[10419351] != 0 {
		t.Fatal("refund failed", totals)
	}
}
