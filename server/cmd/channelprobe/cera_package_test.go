package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func ceraPackageBuyer(t *testing.T, template uint32) (*characters.Store, int64, uint16) {
	t.Helper()
	testItemLifetimeMode(t, true)
	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "buyer.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := store.Create(ctx, "Package", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	box, err := store.GrantBagItem(ctx, role.ID, "package", template, 1, 0, usableCeraPackage)
	if err != nil {
		t.Fatal(err)
	}
	return store, role.ID, box.Slot
}

func TestCeraPackageRejectsPartialOrAmbiguousRewards(t *testing.T) {
	const template = 1000
	store, role, slot := ceraPackageBuyer(t, template)
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE item(id,kind,type,jobs,level);
		INSERT INTO item VALUES(1000,'stackable','[usable cera package]','[all]',1);
		CREATE TABLE package_entry(container_id, source, group_index, ordinal, item_id, count, extra);
		INSERT INTO package_entry VALUES(1000,'package',0,0,1001,2,''),(1000,'package',0,1,1002,3,'')`)
	script := catalog.Script{Cells: []pvf.Token{
		{Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[all]"},
		{Type: 3, Text: "[package data]"}, {Value: 1001}, {Value: 2}, {Value: 1002}, {Value: 3},
		{Type: 3, Text: "[/package data]"},
	}}
	limit := uint32(10)
	resolve := func(id uint32) (catalog.Item, bool) {
		if id == template {
			return catalog.Item{ID: id, Kind: usableCeraPackage, MinimumLevel: 1, Stackable: true, Source: script}, true
		}
		return catalog.Item{ID: id, Kind: "[waste]", Stackable: true, StackLimit: limit}, id == 1001 || id == 1002
	}
	reject := func() {
		t.Helper()
		if _, _, err := openCeraPackage(store, db, role, slot, template, resolve); err == nil {
			t.Fatal("invalid package settled")
		}
		items, err := store.Items(t.Context(), role)
		if err != nil || len(items) != 1 || items[0].Template != template || items[0].Quantity != 1 {
			t.Fatalf("package changed on refusal: %+v %v", items, err)
		}
	}
	permanentItems = false
	reject()
	permanentItems = true
	for _, mutation := range []string{
		"UPDATE item SET level=50", "UPDATE item SET type='[booster selection]'", "UPDATE item SET jobs='[gunner]'",
		"DELETE FROM package_entry", "UPDATE package_entry SET ordinal=2 WHERE ordinal=1",
		"UPDATE package_entry SET group_index=1", "UPDATE package_entry SET extra='choice'", "UPDATE package_entry SET source='avatar'",
		"UPDATE package_entry SET count=0", "UPDATE package_entry SET item_id=1000", "UPDATE package_entry SET item_id=999 WHERE ordinal=1",
		"UPDATE package_entry SET count=11 WHERE ordinal=1", "DELETE FROM package_entry WHERE ordinal=1",
	} {
		exec("SAVEPOINT scenario")
		exec(mutation)
		reject()
		exec("ROLLBACK TO scenario; RELEASE scenario")
	}
	// The second grant fails after consuming the package and placing
	// the first row. Both changes must roll back.
	limit = 2
	reject()
	limit = 10
	script.Cells = append(script.Cells, pvf.Token{Type: 3, Text: "[need material]"})
	reject()
	script.Cells = script.Cells[:len(script.Cells)-1]
	script.Cells[1].Text = "[gunner]"
	reject()
	script.Cells[1].Text = "[all]"
	script.Cells = append(script.Cells, pvf.Token{Type: 3, Text: "[maximum level]"}, pvf.Token{Value: 1})
	_, granted, err := openCeraPackage(store, db, role, slot, template, resolve)
	if err != nil || len(granted) != 2 || granted[0].Count != 2 || granted[1].Count != 3 {
		t.Fatalf("expected both fixed quantities: %+v %v", granted, err)
	}
}

func TestCeraPackageMergedIndex(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to merged CN catalogs")
	}
	path := filepath.Join(dir, "items.db")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("no CN item index")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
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
	for template, want := range map[uint32][]uint32{
		490720278: {490720279, 490720280, 490720281, 490720282, 490720283, 490720284, 490720285, 490720286, 490720290},
		490710136: {490710140, 490710141, 490710142, 490710143, 490710144, 490710145},
	} {
		store, role, slot := ceraPackageBuyer(t, template)
		resolve := tickets.StackableDef
		remaining, granted, err := openCeraPackage(store, db, role, slot, template, resolve)
		if err != nil || remaining.Quantity != 0 || len(granted) != len(want) {
			t.Fatalf("remaining=%d granted=%d err=%v", remaining.Quantity, len(granted), err)
		}
		for i, id := range want {
			row := granted[i]
			if row.Template != id || row.Count != 1 || row.Slot < 65 || row.Slot > 120 {
				t.Fatalf("unexpected grant %d: %+v", i, row)
			}
		}
		if _, _, err := openCeraPackage(store, db, role, slot, template, resolve); err == nil {
			t.Fatal("consumed package opened twice")
		}
		items, err := store.Items(t.Context(), role)
		if err != nil || len(items) != len(want) {
			t.Fatalf("stored rewards: %+v %v", items, err)
		}
		for i, item := range items {
			if item.Template != want[i] || item.Quantity != 1 || item.Space != 0 {
				t.Fatalf("stored reward %d: %+v", i, item)
			}
		}
		t.Logf("fixed package %d granted %d items in order", template, len(items))
	}
}
