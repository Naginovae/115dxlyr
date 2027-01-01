package main

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestWeiyangSelectionNoChargeActual567(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("source")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportWeiyangCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "test.sqlite")
	if e = os.WriteFile(p, data, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	roles, e := store.List(context.Background())
	if e != nil || len(roles) == 0 {
		t.Fatal(e)
	}
	r := roles[0]
	store.Close()
	conn, e := sql.Open("sqlite", p)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], 490015175)
	raw[128], raw[129] = 2, 3
	_, e = conn.Exec(`INSERT INTO migration_item_map VALUES(99999999,?,490015175,48,5,1,'pending_container',?)`, r.ID, raw)
	if e != nil {
		t.Fatal(e)
	}
	conn.Close()
	store, e = characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	var w weiyangSelection567
	var packets []entryPacket
	send := func(k byte, id uint16, b []byte) error {
		packets = append(packets, entryPacket{"test", k, id, b})
		return nil
	}
	event := func(map[string]any) {}
	in := make([]byte, 8)
	binary.LittleEndian.PutUint32(in[2:], 5)
	if e = w.handle(store, r.ID, false, rules, in, send, event); e != nil || len(packets) != 1 || packets[0].Body[0] != 0 {
		t.Fatal(packets, e)
	}
	packets = nil
	if e = w.handle(store, r.ID, true, rules, in, send, event); e != nil || len(packets) != 3 || packets[0].ID != 13 || packets[0].Body[0] != 48 || packets[1].ID != 2043 || packets[2].ID != 1783 || w.selected == nil {
		t.Fatal(packets, e)
	}
	packets = nil
	in[1] = 2
	if e = w.handle(store, r.ID, true, rules, in, send, event); e != nil || len(packets) != 1 || packets[0].Body[0] != 0 {
		t.Fatal(packets, e)
	}
	if _, _, e = store.InspectWeiyangCompass567(context.Background(), r.ID, 5, rules); e != nil {
		t.Fatal("unverified scene charged ticket", e)
	}
	packets = nil
	in[1] = 1
	if e = w.handle(store, r.ID, true, rules, in, send, event); e != nil || w.selected != nil || len(packets) != 1 || packets[0].Body[0] != 1 {
		t.Fatal(packets, e)
	}
	packets = nil
	in[7] = 1
	if e = w.handle(store, r.ID, true, rules, in, send, event); e != nil || len(packets) != 0 {
		t.Fatal("unknown padding replied", e)
	}
}
