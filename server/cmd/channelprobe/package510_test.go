package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestPackage510StrictSlotAndRetry(t *testing.T) {
	const gift = 490720278
	store, role, ordinary := ceraPackageBuyer(t, 8474)
	ctx := t.Context()
	if err := store.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	g, err := store.GrantBagItem(ctx, role, "forest", gift, 2, 0, usableCeraPackage)
	if err != nil || g.Slot != 66 || ordinary != 65 {
		t.Fatal("unexpected test slots", g, ordinary, err)
	}
	var gate package510Gate
	request := []byte{66, 0, 0, 0, 0, 0, 0, 0}
	resolve := func(id uint32) (catalog.Item, bool) {
		kind := "[waste]"
		if id == gift {
			kind = usableCeraPackage
		}
		return catalog.Item{ID: id, Kind: kind, Stackable: true}, true
	}
	calls := 0
	open := func(slot uint16, id uint32) (characters.Item, []characters.BoosterGranted, error) {
		calls++
		if slot != g.Slot || id != gift {
			t.Fatalf("wrong item chosen %d %d", slot, id)
		}
		if calls == 1 {
			return characters.Item{}, nil, errors.New("consumable bag full")
		}
		return store.UseBooster(ctx, characters.BoosterUse{
			Role: role, Slot: slot, Template: id, Count: 1,
			Rewards: []characters.BoosterReward{{Stackable: true, Template: 490720279, Count: 1, SlotMin: 65, SlotMax: 120}},
		})
	}
	for _, bad := range [][]byte{nil, request[:7], append(bytes.Clone(request), 0),
		{66, 0, 1, 0, 0, 0, 0, 0}, {66, 0, 0, 0, 0, 0, 0, 1}, {66, 1, 0, 0, 0, 0, 0, 0},
		{64, 0, 0, 0, 0, 0, 0, 0}, {65, 0, 0, 0, 0, 0, 0, 0}, {67, 0, 0, 0, 0, 0, 0, 0}} {
		if _, err := gate.use(store, role, bad, true, resolve, open); err == nil {
			t.Fatalf("accepted %x", bad)
		}
	}
	if _, err := gate.use(store, role, request, false, resolve, open); err != errPackage510Town || calls != 0 {
		t.Fatal("unexpected call outside town", calls, err)
	}
	fail, useErr := gate.use(store, role, request, true, resolve, open)
	if useErr == nil || calls != 1 {
		t.Fatal("expected bag rejection")
	}
	packets, err := fail.notifications(store, role, useErr)
	if err != nil || len(packets) != 1 || packets[0].Kind != 0 || packets[0].ID != 12 {
		t.Fatal("missing failure notice", err)
	}
	success, useErr := gate.use(store, role, request, true, resolve, open)
	if useErr != nil || len(success.grants) != 1 {
		t.Fatal("retry failed", useErr)
	}
	dup, useErr := gate.use(store, role, request, true, resolve, open)
	if useErr != errPackage510Duplicate || calls != 2 {
		t.Fatal("rapid duplicate consumed another package", calls, useErr)
	}
	packets, err = dup.notifications(store, role, useErr)
	if err != nil || len(packets) != 3 || binary.LittleEndian.Uint32(packets[0].Body[9:13]) != 1 {
		t.Fatal("duplicate must refresh the remaining stack", err)
	}
	items, err := store.Items(ctx, role)
	if err != nil || len(items) != 3 || items[0].Template != 8474 || items[0].Quantity != 1 ||
		items[1].Template != gift || items[1].Quantity != 1 || items[2].Template != 490720279 || items[2].Quantity != 1 {
		t.Fatalf("invalid final inventory %+v %v", items, err)
	}
}

// Replay the observed application request on a private checkpoint copy.
func TestPackage510CNCheckpoint(t *testing.T) {
	path, dir := os.Getenv("DNF_TEST_CHECKPOINT"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if path == "" || dir == "" {
		t.Skip("set DNF_TEST_CHECKPOINT and DNF_TEST_CATALOG_DIR for integration")
	}
	testItemLifetimeMode(t, true)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(t.TempDir(), "copy.sqlite")
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := characters.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	index, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	index.SetMaxOpenConns(1)
	archive, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	archive.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(archive)
	if err != nil {
		t.Fatal(err)
	}
	roles, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		items, err := store.Items(t.Context(), r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if box, ok := findSlotItem(items, 0, 66); !ok || box.Template != 490720278 || box.Quantity != 1 {
			continue
		}
		open := func(slot uint16, template uint32) (characters.Item, []characters.BoosterGranted, error) {
			return openCeraPackage(store, index, r.ID, slot, template, tickets.StackableDef)
		}
		request := []byte{0x42, 0, 0, 0, 0, 0, 0, 0}
		var gate package510Gate
		result, err := gate.use(store, r.ID, request, true, tickets.StackableDef, open)
		if err != nil || len(result.grants) != 9 {
			t.Fatal("open failed", result, err)
		}
		packets, err := result.notifications(store, r.ID, nil)
		if err != nil || len(packets) != 3 {
			t.Fatal("invalid package notifications", err)
		}
		for n, id := range []uint16{14, 13, 12} {
			if packets[n].Kind != 0 || packets[n].ID != id {
				t.Fatalf("unexpected packet kind=%d id=%d", packets[n].Kind, packets[n].ID)
			}
		}
		for _, grant := range result.grants {
			expected := gamewire.StoredItemRecord(characters.Item{Slot: grant.Slot, Template: grant.Template, Quantity: 1})
			if !bytes.Contains(packets[1].Body, expected[:]) {
				t.Fatalf("missing reward %d", grant.Template)
			}
			if grant.Slot == 66 && !bytes.Equal(packets[0].Body[3:], expected[:]) {
				t.Fatal("reused slot was reported empty")
			}
		}
		// A fresh session must still check the replacement item.
		var another package510Gate
		if _, err := another.use(store, r.ID, request, true, tickets.StackableDef, open); err != errPackage510Item {
			t.Fatalf("accepted a non-package on replay: %v", err)
		}
		t.Logf("slot=%d template=%d grants=%d packets=14/13/12", result.slot, result.template, len(result.grants))
		return
	}
	t.Fatal("expected a single forest package in slot 66 of the checkpoint")
}
