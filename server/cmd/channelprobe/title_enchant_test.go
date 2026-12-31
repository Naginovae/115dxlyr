package main

import (
	"bytes"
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

func TestOrdinaryEnchantCNSession(t *testing.T) {
	dir, path := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if dir == "" || path == "" {
		t.Skip("requires current CN catalog")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, e := pvf.OpenScriptCache(path)
	check(e)
	defer a.Close()
	a.SetPermanentItems(true)
	eq, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	oldItem := itemByTemplate
	defer func() { itemByTemplate = oldItem }()
	itemByTemplate = eq.Item
	titles, e := catalog.ImportTitleEnchant(a)
	check(e)
	cards, e := catalog.ImportOrdinaryEnchant(a, eq)
	check(e)
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), a.Snapshot().Checksum)
	check(e)
	ctx := t.Context()
	db, e := characters.Open(filepath.Join(t.TempDir(), "enchant.sqlite"))
	check(e)
	defer db.Close()
	check(db.OpenGameplay(ctx))
	r, e := db.Create(ctx, "Sword", 11, make([]byte, 12))
	check(e)
	r.Level = 115
	weapon, e := db.Collect(ctx, r.ID, "weapon", 101031211, 48)
	check(e)
	coat, e := db.Collect(ctx, r.ID, "coat", 100051414, 60)
	check(e)
	w, e := db.MoveItem(ctx, r.ID, 0, weapon.Slot, 3, 12, weapon.Template)
	check(e)
	bead, e := db.GrantBagItem(ctx, r.ID, "bead", 490718470, 1, 1000, "[enchant waste]")
	check(e)
	window := make(titleEnchantSession)
	try := func(item characters.Item, ready, success, replay bool) {
		t.Helper()
		wire := make([]byte, 16)
		binary.LittleEndian.PutUint16(wire[1:], bead.Slot)
		wire[3] = item.Space
		binary.LittleEndian.PutUint16(wire[4:], item.Slot)
		request, b, again, err := window.apply(db, titles, cards, starter, r, "test", 6, wire, time.Unix(800, 0), ready)
		if (err == nil) != success || again != replay || (b[0] == 1) != success {
			t.Fatal(err, b, again)
		}
		if success {
			if !bytes.Equal(b, []byte{1, 3, 12, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) {
				t.Fatal("ordinary C272", b)
			}
			items, err := db.Items(ctx, r.ID)
			check(err)
			out := titleSlotUpdates(request, items)
			empty := gamewire.EmptyItemRecord(bead.Slot)
			if len(out) != 2 || out[0].ID != 14 || binary.LittleEndian.Uint32(out[0].Body[3+14:]) != 490712396 || !bytes.Equal(out[1].Body[3:], empty[:]) {
				t.Fatal("missing card or bead still present")
			}
		}
	}
	try(w, false, false, false)
	try(coat, true, false, false)
	try(w, true, true, false)
	try(w, true, true, true)
	items, e := db.Items(ctx, r.ID)
	check(e)
	for _, it := range items {
		if it.Template == bead.Template {
			t.Fatal("bead not consumed")
		}
		if it.Template == weapon.Template {
			meta, e := gamewire.ReadItemStateMetadata(it.State)
			check(e)
			if meta.Card != 490712396 || meta.CardLevel != 0 {
				t.Fatal("bad card state", meta)
			}
		}
	}
	oldFame, oldCard := fameByTemplate, fameByCard
	defer func() { fameByTemplate, fameByCard = oldFame, oldCard }()
	fameByTemplate = func(uint32) (uint32, error) { return 20, nil }
	fameByCard = cards.CardFame
	if got, missing := wornFame(items); got != 20+156 || len(missing) > 0 {
		t.Fatalf("weapon and card fame %d, unresolved %v", got, missing)
	}
}

func TestTitleEnchantCNSession(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires current CN catalog")
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	rules, err := catalog.ImportTitleEnchant(a)
	if err != nil {
		t.Fatal(err)
	}
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), a.Snapshot().Checksum)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	s, err := characters.Open(filepath.Join(t.TempDir(), "title.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := s.Create(ctx, "Sword", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	r.Level = 115
	title, err := s.Collect(ctx, r.ID, "title", 400330837, 0)
	if err != nil {
		t.Fatal(err)
	}
	bead, err := s.GrantBagItem(ctx, r.ID, "bead", 490719061, 2, 1000, "[auto enchant]")
	if err != nil {
		t.Fatal(err)
	}
	request := make([]byte, 16)
	binary.LittleEndian.PutUint16(request[1:], bead.Slot)
	binary.LittleEndian.PutUint16(request[4:], title.Slot)
	clock := time.Unix(100, 950000000)
	window := make(titleEnchantSession)
	try := func(at time.Time, ready, success, replay bool) []byte {
		t.Helper()
		req, b, prev, err := window.apply(s, rules, nil, starter, r, "test", 3, request, at, ready)
		if (err == nil) != success || prev != replay || (b[0] == 1) != success {
			t.Fatal(err, b, prev)
		}
		if !success {
			return b
		}
		if len(b) != 16 || binary.LittleEndian.Uint16(b[9:]) != 30012 || b[11] == 0 {
			t.Fatal(b)
		}
		items, err := s.Items(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		updates := titleSlotUpdates(req, items)
		if len(updates) != 2 || updates[0].Body[0] != req.TargetSpace || !bytes.Equal(updates[0].Body[100:103], b[9:12]) {
			t.Fatal("N14 title differs from S272")
		}
		return b
	}
	try(clock, false, false, false)
	ack := try(clock, true, true, false)
	if got := try(clock.Add(150*time.Millisecond), true, true, true); !bytes.Equal(ack, got) {
		t.Fatal("rerolled on retransmission")
	}
	try(clock.Add(1200*time.Millisecond), true, true, false)
	try(clock.Add(2500*time.Millisecond), true, false, false)
	worn, err := s.MoveItem(ctx, r.ID, 0, title.Slot, 3, 13, title.Template)
	if err != nil {
		t.Fatal(err)
	}
	bead, err = s.GrantBagItem(ctx, r.ID, "next", 490719061, 1, 1000, "[auto enchant]")
	if err != nil {
		t.Fatal(err)
	}
	request[3] = 3
	binary.LittleEndian.PutUint16(request[1:], bead.Slot)
	binary.LittleEndian.PutUint16(request[4:], worn.Slot)
	ack = try(clock.Add(4*time.Second), true, true, false)
	items, err := s.Items(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range items {
		if it.Template == bead.Template {
			t.Fatal("bead not consumed")
		}
		if it.ID == title.ID && it.Space == 3 && len(it.State) == 212 && bytes.Equal(it.State[97:100], ack[9:12]) {
			found = true
		}
	}
	if !found {
		t.Fatal("equipped title lost or not updated")
	}
}
