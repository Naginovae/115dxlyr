package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSoulWeaponSelection567Actual(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires actual current catalogs")
	}
	db, e := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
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
	src := selectionSource{db, tickets, gear}
	ctx := t.Context()
	const boxID uint32 = 490016433
	const selected uint32 = 101010993
	plan, e := src.load(ctx, boxID, 115)
	if e != nil {
		t.Fatal(e)
	}
	if !plan.roleBoundWeapon || plan.mode != 1 || len(plan.groups) != 76 {
		t.Fatalf("unexpected soul weapon shape %+v", plan)
	}
	unique := map[uint32]bool{}
	rows := 0
	for i, g := range plan.groups {
		if g.Group != "[equipment]" {
			t.Fatal("non-equipment group")
		}
		for j, row := range g.Rows {
			v, e := src.reward(ctx, boxID, plan, i, j)
			if e != nil || v.Template != uint32(row[0]) || v.Count != 1 || v.Stackable {
				t.Fatalf("source candidate %d/%d %d: %+v %v", g.Category, g.Subcategory, row[0], v, e)
			}
			unique[v.Template] = true
			rows++
		}
	}
	if rows != 1962 || len(unique) != 962 {
		t.Fatalf("source rows=%d unique=%d", rows, len(unique))
	}
	t.Logf("current PVF 76 categories / %d source rows / %d unique weapons", rows, len(unique))
	request, e := hex.DecodeString("6500010000000002314e050600000000")
	if e != nil {
		t.Fatal(e)
	}
	g, ords, e := plan.choices(request)
	if e != nil || len(ords) != 1 || uint32(plan.groups[g].Rows[ords[0]][0]) != selected {
		t.Fatalf("actual request %d %v %v", g, ords, e)
	}
	testItemLifetimeMode(t, true)
	save := filepath.Join(t.TempDir(), "soul-weapon.sqlite")
	store, e := characters.Open(save)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	created, e := store.Create(ctx, "Soul", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	role := created.ID
	box, e := store.GrantBagItem(ctx, role, "soul-test-box", boxID, 1, 1, "[booster selection]")
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
	// The recorded player had an expanded bag; seed only the isolated fixture
	// slot to replay the exact slot101 payload. No current save is opened.
	raw, e := sql.Open("sqlite", save)
	if e != nil {
		t.Fatal(e)
	}
	res, e := raw.Exec("UPDATE stackable_items SET slot=101 WHERE character_id=? AND slot=? AND template=?", role, box.Slot, boxID)
	if e != nil {
		t.Fatal(e)
	}
	n, e := res.RowsAffected()
	raw.Close()
	if e != nil || n != 1 {
		t.Fatal("fixture relocation failed")
	}
	store, e = characters.Open(save)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	player := characters.Role{ID: role, Level: 115, Profession: 0}
	before, e := store.Items(ctx, role)
	if e != nil {
		t.Fatal(e)
	}
	open := func(r characters.Role, p []byte) ([]characters.BoosterGranted, error) {
		_, got, e := openSingleSelection(store, r, boxID, p, db, tickets, gear, true, false)
		return got, e
	}
	other := player
	other.Profession = 1
	if _, e := open(other, request); e == nil {
		t.Fatal("another profession accepted same weapon")
	}
	bad := bytes.Clone(request)
	bad[6], bad[7] = 2, 0
	binary.LittleEndian.PutUint32(bad[8:], 102010640)
	if _, e := open(player, bad); e == nil {
		t.Fatal("cross profession category accepted")
	}
	bad = bytes.Clone(request)
	bad[6], bad[7] = 10, 4
	if _, e := open(player, bad); e == nil {
		t.Fatal("empty authored cell accepted")
	}
	bad = bytes.Clone(request)
	binary.LittleEndian.PutUint32(bad[8:], 999999999)
	if _, e := open(player, bad); e == nil {
		t.Fatal("unlisted weapon accepted")
	}
	after, e := store.Items(ctx, role)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("refusal altered inventory")
	}
	got, e := open(player, request)
	if e != nil || len(got) != 1 || got[0].Template != selected || got[0].Count != 1 {
		t.Fatalf("actual soul weapon choice %+v %v", got, e)
	}
	after, e = store.Items(ctx, role)
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := findSlotItem(after, 0, 101); ok {
		t.Fatal("box not consumed")
	}
	item, ok := findSlotItem(after, 0, got[0].Slot)
	if !ok || item.Template != selected || item.ID <= 0 {
		t.Fatalf("missing actual choice %+v", item)
	}
	if _, e := open(player, request); e == nil {
		t.Fatal("depleted box replay accepted")
	}
}
