package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestQuality567Actual(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires current PVF")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	const target uint32 = 101040834
	playerJob, e := tickets.SelectionProfessionJob(0)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		id     uint32
		lo, hi int
	}{{490036772, 100, 100}, {15, 0, 100}, {897, 0, 100}} {
		s, e := tickets.StackableScript(v.id)
		if e != nil {
			t.Fatal(e)
		}
		r, e := catalog.ParseKaleido567(v.id, s)
		if e != nil {
			t.Fatalf("%d: %v", v.id, e)
		}
		if r.Min != v.lo || r.Max != v.hi {
			t.Fatalf("%d: wrong range %+v", v.id, r)
		}
		it, ok := gear.Item(target)
		if !ok {
			t.Fatal("source target absent")
		}
		if e = r.RequireTarget(it, playerJob, 115); e != nil {
			t.Fatalf("target %d with %d: %v", target, v.id, e)
		}
		if it, ok := gear.Item(400330814); ok {
			if r.RequireTarget(it, playerJob, 115) == nil {
				t.Fatal("title accepted")
			}
		}
	}
	testItemLifetimeMode(t, true)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "quality.sqlite")
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	role, e := store.Create(ctx, "Quality", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	role.Level = 115
	it, e := store.Collect(ctx, role.ID, "quality-target", target, 60)
	if e != nil {
		t.Fatal(e)
	}
	fixed, e := store.GrantBagItem(ctx, role.ID, "quality-fixed", 490036772, 2, 100, "[etc]")
	if e != nil {
		t.Fatal(e)
	}
	normal, e := store.GrantBagItem(ctx, role.ID, "quality-normal", 15, 1, 100, "[etc]")
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
	raw, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	core := make([]byte, 212)
	le := binary.LittleEndian
	le.PutUint16(core, it.Slot)
	le.PutUint32(core[2:], target)
	le.PutUint32(core[6:], 12345678)
	le.PutUint16(core[11:], 60)
	core[10] = 13
	core[20] = 3
	core[132] = 4
	core[208] = 7
	if _, e = raw.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", it.ID, role.ID, core, "test"); e != nil {
		t.Fatal(e)
	}
	raw.Close()
	store, e = characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	req := func(b characters.Item) []byte {
		q := make([]byte, 16)
		le.PutUint16(q, it.Slot)
		le.PutUint32(q[2:], target)
		le.PutUint16(q[7:], b.Slot)
		le.PutUint32(q[11:], b.Template)
		return q
	}
	before, e := store.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	body := req(fixed)
	invalid := bytes.Clone(body)
	le.PutUint32(invalid[2:], 123)
	if _, e = processEquipmentQuality567(ctx, store, role, gear, tickets, invalid, 1, true); e == nil {
		t.Fatal("wrong target accepted")
	}
	if _, e = processEquipmentQuality567(ctx, store, role, gear, tickets, body, 1, false); e == nil {
		t.Fatal("non-town accepted")
	}
	invalid = bytes.Clone(body)
	invalid[10] = 1
	if _, e = processEquipmentQuality567(ctx, store, role, gear, tickets, invalid, 1, true); e == nil {
		t.Fatal("unsupported vault accepted")
	}
	after, e := store.Items(ctx, role.ID)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("refusal mutated save")
	}
	packets, e := processEquipmentQuality567(ctx, store, role, gear, tickets, body, 2, true)
	if e != nil {
		t.Fatal(e)
	}
	if len(packets) != 2 {
		t.Fatalf("packets=%+v", packets)
	}
	got, e := store.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	g, ok := findSlotItem(got, 0, it.Slot)
	if !ok || g.ID != it.ID {
		t.Fatal("target identity changed")
	}
	expected := bytes.Clone(core)
	le.PutUint32(expected[6:], catalog.MaxSuperiorQualitySeed567)
	if !bytes.Equal(expected, g.State) {
		t.Fatalf("raw state changed beyond quality: %x", g.State)
	}
	b, ok := findSlotItem(got, 0, fixed.Slot)
	if !ok || b.Quantity != 1 {
		t.Fatal("fixed material not consumed once")
	}
	if _, e = processEquipmentQuality567(ctx, store, role, gear, tickets, body, 2, true); e != nil {
		t.Fatal(e)
	}
	after, e = store.Items(ctx, role.ID)
	if e != nil || !reflect.DeepEqual(got, after) {
		t.Fatal("replay mutated inventory")
	}
	if _, e = processEquipmentQuality567(ctx, store, role, gear, tickets, req(normal), 3, true); e != nil {
		t.Fatal(e)
	}
	after, e = store.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	g, ok = findSlotItem(after, 0, it.Slot)
	if !ok || g.ID != it.ID {
		t.Fatal("target identity lost")
	}
	if _, ok = findSlotItem(after, 0, normal.Slot); ok {
		t.Fatal("normal coupon not consumed")
	}
	if len(g.State) != 212 {
		t.Fatal("quality core lost")
	}
	copy(expected[6:10], g.State[6:10])
	if !bytes.Equal(expected, g.State) {
		t.Fatal("random quality altered unrelated core")
	}
}

// Captured stage-52 normal/fixed requests; all four inventory rows are
// reproduced in a disposable save with the original slots and quantities.
func TestQuality567CapturedRequests(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires current PVF")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	testItemLifetimeMode(t, true)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "quality-captured.sqlite")
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	role, e := store.Create(ctx, "QualityCaptured", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	role.Level = 115
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []struct {
		slot uint16
		tpl  uint32
		dur  uint16
	}{{14, 100051304, 60}, {16, 100323425, 0}} {
		if _, e = db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,?,?,?,?)", role.ID, p.slot, p.tpl, p.dur, p.tpl); e != nil {
			t.Fatal(e)
		}
	}
	for _, p := range []struct {
		slot   uint16
		tpl, n uint32
	}{{69, 490036772, 12}, {85, 15, 14}} {
		if _, e = db.Exec("INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,?,?,?)", role.ID, p.slot, p.tpl, p.n); e != nil {
			t.Fatal(e)
		}
	}
	db.Close()
	store, e = characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	le := binary.LittleEndian
	for j, p := range []struct {
		body        []byte
		target, box uint16
		count       uint32
		fix         bool
	}{{[]byte{0x0e, 0, 0x68, 0xa9, 0xf6, 5, 0, 0x45, 0, 0, 0, 0, 0, 0, 0, 0}, 14, 69, 11, true}, {[]byte{0x10, 0, 0x61, 0xd0, 0xfa, 5, 0, 0x55, 0, 0, 0, 0, 0, 0, 0, 0}, 16, 85, 13, false}} {
		list, e := store.Items(ctx, role.ID)
		if e != nil {
			t.Fatal(e)
		}
		old, ok := findSlotItem(list, 0, p.target)
		if !ok {
			t.Fatal("missing fixture")
		}
		out, e := processEquipmentQuality567(ctx, store, role, gear, tickets, p.body, uint16(100+j), true)
		if e != nil {
			t.Fatal(e)
		}
		if len(out) != 2 {
			t.Fatal("expected N14 then S81")
		}
		list, e = store.Items(ctx, role.ID)
		if e != nil {
			t.Fatal(e)
		}
		new, ok := findSlotItem(list, 0, p.target)
		if !ok || new.ID != old.ID || new.Template != old.Template || new.Durability != old.Durability || len(new.State) != 212 {
			t.Fatal("target changed unrelated fields")
		}
		if p.fix && le.Uint32(new.State[6:]) != catalog.MaxSuperiorQualitySeed567 {
			t.Fatal("100% fixed action not applied")
		}
		b, ok := findSlotItem(list, 0, p.box)
		if !ok || b.Quantity != p.count {
			t.Fatal("wrong material remaining")
		}
		if _, e = processEquipmentQuality567(ctx, store, role, gear, tickets, p.body, uint16(100+j), true); e != nil {
			t.Fatal(e)
		}
		after, e := store.Items(ctx, role.ID)
		if e != nil || !reflect.DeepEqual(list, after) {
			t.Fatal("duplicate captured request consumed stock")
		}
	}
}
