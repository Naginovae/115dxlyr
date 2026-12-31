package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestOathNodePacketsCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := lookup.OathSelections()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "nodes.sqlite")
	open := func() *characters.Store {
		t.Helper()
		db, err := characters.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		if err = db.OpenGameplay(ctx); err != nil {
			db.Close()
			t.Fatal(err)
		}
		return db
	}
	db := open()
	defer func() { db.Close() }()
	create := func(name string) int64 {
		t.Helper()
		r, err := db.Create(ctx, name, 0, make([]byte, 10))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = db.AddExperience(ctx, r.ID, name, 1, func(uint64) byte { return 115 }); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	role := create("first")
	const first, same, other = 100610072, 100610073, 100610068
	equip := func(id uint32) {
		t.Helper()
		item, err := db.Collect(ctx, role, fmt.Sprintf("node/%d/%d", role, id), id, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.SwapOathEquipment(ctx, role, 0, item.Slot, 3, 49, id, 0, lookup.Item); err != nil {
			t.Fatal(err)
		}
	}
	req := func(id uint32, n uint32) []byte {
		p := make([]byte, 16)
		p[0] = 23
		binary.LittleEndian.PutUint32(p[1:], id)
		binary.LittleEndian.PutUint32(p[5:], n)
		return p
	}
	check := func(body []byte, want int) {
		t.Helper()
		p, err := oathNodePackets(db, rules, role, body)
		if want < 0 {
			if err == nil || len(p) != 1 || p[0].ID != 2382 || p[0].Kind != 1 || !bytes.Equal(p[0].Body, append([]byte{0, 1}, make([]byte, 14)...)) {
				t.Fatalf("bad failure %v %v", p, err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if want == 0 {
			if len(p) != 0 {
				t.Fatal("unrelated response", p)
			}
			return
		}
		if body != nil {
			if len(p) != 2 || p[0].Kind != 1 || p[0].ID != 2382 || !bytes.Equal(p[0].Body, append([]byte{1}, make([]byte, 15)...)) {
				t.Fatal("missing success", p)
			}
			p = p[1:]
		}
		if len(p) != 1 || p[0].ID != 2833 || p[0].Kind != 0 || !bytes.Equal(p[0].Body, append([]byte{byte(want)}, make([]byte, 15)...)) {
			t.Fatalf("bad snapshot %v want %d", p, want)
		}
	}
	check(nil, 0)
	check(req(first, 1), 0)
	equip(first)
	check(nil, 1)
	check(req(other, 2), 0)
	check(req(same, 3)[:9], 3)
	check(req(first, 3), 3)
	check(req(first, 0), -1)
	check(req(first, 4), -1)
	check([]byte{1}, -1)
	check(nil, 3)
	equip(other)
	check(nil, 1)
	check(req(other, 2), 2)
	equip(same)
	check(nil, 3)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	check(nil, 3)
	if _, err = db.SwapOathEquipment(ctx, role, 3, 49, 0, 40, same, 0, lookup.Item); err != nil {
		t.Fatal(err)
	}
	check(nil, 0)
	check(req(first, 1), 0)
	role = create("second")
	equip(first)
	check(nil, 1)
}
