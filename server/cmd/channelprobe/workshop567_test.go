package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkshopRouteActual567(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("actual snapshot and source")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	cat, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		if v, ok := cat.StackableDef(id); ok {
			return v, true
		}
		return gear.Item(id)
	}
	b, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "test.sqlite")
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	ctx := context.Background()
	roles, e := store.List(ctx)
	if e != nil {
		t.Fatal(e)
	}
	role := roles[0]
	var w workshopSession567
	var opts workshopOptions567
	pld := make([]byte, 16)
	pld[0] = 1
	binary.LittleEndian.PutUint32(pld[1:], 292)
	binary.LittleEndian.PutUint32(pld[5:], 490718832)
	binary.LittleEndian.PutUint32(pld[9:], 1)
	type packet struct {
		k  byte
		id uint16
		b  []byte
	}
	var sent []packet
	send := func(k byte, id uint16, b []byte) error {
		sent = append(sent, packet{k, id, append([]byte(nil), b...)})
		return nil
	}
	event := func(map[string]any) {}
	call := func(cmd, seq uint16, b []byte, town bool) (bool, error) {
		return w.handle(opts, store, role, "isolated-route", cmd, seq, b, town, true, a, gear, nil, nil, lookup, send, event)
	}
	if h, e := call(2408, 1, pld, true); h || e != nil || len(sent) != 0 {
		t.Fatal("default unexpectedly enabled", h, e)
	}
	opts.emblemDisjoint = true
	if e = w.seedCommon(store, role.ID, lookup, true, send); e != nil || len(sent) != 2 || sent[0].b[0] != 45 || sent[1].id != 2909 {
		t.Fatal(sent, e)
	}
	sent = nil
	bad := append([]byte(nil), pld...)
	bad[14] = 7
	if h, e := call(2408, 1, bad, true); !h || e != nil || len(sent) != 0 {
		t.Fatal("invalid shape sent", h, e)
	}
	if h, e := call(2408, 1, pld, false); !h || e != nil || len(sent) != 1 || sent[0].b[0] != 0 {
		t.Fatal("outside town accepted", sent, e)
	}
	sent = nil
	if h, e := call(2408, 2, pld, true); !h || e != nil || len(sent) != 3 || sent[0].id != 13 || sent[1].b[0] != 45 || sent[2].id != 2408 || sent[2].b[0] != 1 {
		t.Fatal("expected refresh+ack", len(sent), e)
	}
	items, e := store.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	var qty uint32
	for _, v := range items {
		if v.Space == 0 && v.Slot == 292 && v.Template == 490718832 {
			qty = v.Quantity
		}
	}
	if qty != 3 {
		t.Fatal("expected one real debit", qty)
	}
	rows, e := store.AccountCommonRows567(ctx, role.ID)
	if e != nil || len(rows) != 2 {
		t.Fatal(rows, e)
	}
	before := rows[1].Quantity
	sent = nil
	if h, e := call(2408, 2, pld, true); !h || e != nil || len(sent) != 3 {
		t.Fatal("replay", e)
	}
	rows, e = store.AccountCommonRows567(ctx, role.ID)
	if e != nil || rows[1].Quantity != before {
		t.Fatal("replayed reward", rows, e)
	}
	t.Log("default off, malformed request ignored, non-town rejected, current main/space45 refresh then old exact ack; same seq no spend")
}
