package main

import (
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestNoArmoryCatalog(t *testing.T) {
	a, err := loadArmoryCatalog(nil, nil)
	if err != nil || a != nil || a.allows(100002713) || a.registers(100002713) || a.journalWindow(400001692) {
		t.Fatalf("missing archive: %v %v", a, err)
	}
	if b, err := a.snapshot(nil, 0, nil); err != nil || b != nil {
		t.Fatalf("unexpected snapshot: %x %v", b, err)
	}
	if c, err := a.credits([]uint32{1}, 100002713); err != nil || c != nil {
		t.Fatalf("unexpected credits: %v %v", c, err)
	}
}

func openArmoryTestCatalog(t *testing.T) *armoryCatalog {
	t.Helper()
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to the CN script cache")
	}
	ar, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ar.Close() })
	eq, err := catalog.NewPVFEquipmentLookup(ar)
	if err != nil {
		t.Fatal(err)
	}
	a, err := loadArmoryCatalog(ar, eq)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestArmoryCNDisjointSelection(t *testing.T) {
	a := openArmoryTestCatalog(t)
	if len(a.initial) != 12 || !a.registers(100002713) || a.journalWindow(100002713) || !a.registers(400001692) || !a.journalWindow(400001692) || !a.allows(1000) || a.registers(1000) || a.allows(0) {
		t.Fatalf("unexpected armory NPC rules or initial rows: %d", len(a.initial))
	}
	// Actual C26 selected a mix of old pieces and 115 drops. One template
	// occurs in two slots, so the 23 pieces occupy 22 journal records.
	selected := []uint32{100201090, 100101183, 100401596, 100391022, 100251132, 100345985, 100345985, 100401592, 101030473, 20002, 22002, 24002, 400270175, 400220171, 400170171, 400120172, 400070177, 101030782, 400070174, 400120169, 400170168, 400220168, 400270172}
	rows, err := a.credits(selected, 100002713)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 22 {
		t.Fatalf("got %d entries", len(rows))
	}
	for _, r := range rows {
		want := uint32(1)
		if r.Template == 100345985 {
			want = 2
		}
		if r.Count != want || r.Maximum != 99 {
			t.Fatalf("unexpected journal credit %+v", r)
		}
	}
	rows, err = a.credits([]uint32{20002, 100313750}, 1000)
	if err != nil || len(rows) != 1 || rows[0].Template != 100313750 || rows[0].Maximum != 1 {
		t.Fatalf("ordinary NPC and oath cap: %+v %v", rows, err)
	}
	if _, err = a.credits(selected, 0); err == nil {
		t.Fatal("unrecognized NPC accepted")
	}
	if _, err = a.credits([]uint32{0}, 100002713); err == nil {
		t.Fatal("unrecognized equipment accepted")
	}
	store, role := soloStore(t)
	body, err := a.snapshot(store, role.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	seed := make(map[uint32]uint32)
	for i := 0; i < 2048; i++ {
		id := binary.LittleEndian.Uint32(body[i*8:])
		if id != 0 {
			seed[id] = binary.LittleEndian.Uint32(body[i*8+4:])
		}
	}
	if len(seed) != 12 || seed[100401592] != 11 {
		t.Fatalf("seed snapshot: %+v", seed)
	}
}

func TestArmoryWornStagesCN(t *testing.T) {
	a := openArmoryTestCatalog(t)
	if got, err := a.wornArmoryStages([]characters.Item{{Space: 3, Slot: 14, Template: 100051423}}, nil); err != nil || got[0] != 2 {
		t.Fatalf("CN loose ascended armor independent of name index: %v %v", got, err)
	}
	root := os.Getenv("DNF_TEST_CATALOG_DIR")
	if root == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to the CN catalogs folder")
	}
	index, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(root, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	for id, want := range map[uint32]uint32{100051277: 0, 100051386: 1, 100051392: 1, 100051413: 2, 100051423: 2, 100061187: 2} {
		got, err := a.wornArmoryStages([]characters.Item{{Space: 3, Slot: 14, Template: id}, {Space: 0, Slot: 15, Template: 100151222}, {Space: 3, Slot: 16, Template: 100151222}, {Space: 3, Slot: 17, Template: 100251234}, {Space: 3, Slot: 18, Template: 100201196}}, index)
		if err != nil || got != [5]uint32{want, 0, 0, 2, 2} {
			t.Fatalf("template %d: %v %v", id, got, err)
		}
	}
}
