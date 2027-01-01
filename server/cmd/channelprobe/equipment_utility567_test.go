package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestEquipmentUtility567Actual(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	save := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if dir == "" || save == "" {
		t.Skip("actual source and migrated data required")
	}
	ck := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7")
	ck(e)
	archive, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	ck(e)
	defer archive.Close()
	eq, e := catalog.NewPVFEquipmentLookup(archive)
	ck(e)
	tickets, e := catalog.ImportUpgradeTicketCatalog(archive)
	ck(e)
	rules, e := catalog.ImportInheritance567(archive)
	ck(e)
	if rules.Payments[0] != 25000 || rules.Payments[10401346] != 5 {
		t.Fatal(rules.Payments)
	}
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "equipment.sqlite")
	in, e := os.Open(save)
	ck(e)
	out, e := os.Create(path)
	ck(e)
	_, e = io.Copy(out, in)
	ck(e)
	ck(in.Close())
	ck(out.Close())
	// Damage only the backed-up real equipped weapon and install one known
	// real PVF coupon into an unused test slot. This is a test clone only.
	sqlDB, e := sql.Open("sqlite", path)
	ck(e)
	var weaponID int64
	var state []byte
	ck(sqlDB.QueryRow("SELECT i.id,g.state FROM items i JOIN item_growth g ON g.item_id=i.id WHERE i.character_id=1 AND i.space=3 AND i.slot=12 AND i.template=101040834").Scan(&weaponID, &state))
	if len(state) != 212 || state[87] != 8 || binary.LittleEndian.Uint32(state[208:]) == 0 {
		t.Fatal("real weapon fixture unavailable")
	}
	damaged := bytes.Clone(state)
	binary.LittleEndian.PutUint16(damaged[11:], 20)
	_, e = sqlDB.Exec("UPDATE items SET durability=20 WHERE id=?", weaponID)
	ck(e)
	_, e = sqlDB.Exec("UPDATE item_growth SET state=? WHERE item_id=?", damaged, weaponID)
	ck(e)
	var slot uint16
	for j := uint16(100); j < 176; j++ {
		var n int
		ck(sqlDB.QueryRow("SELECT (SELECT count(*) FROM items WHERE character_id=1 AND space=0 AND slot=?)+(SELECT count(*) FROM stackable_items WHERE character_id=1 AND slot=?)", j, j).Scan(&n))
		if n == 0 {
			slot = j
			break
		}
	}
	if slot == 0 {
		t.Fatal("no free coupon test slot")
	}
	_, e = sqlDB.Exec("INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(1,?,10149711,2)", slot)
	ck(e)

	// Current user's 115 gear is PVF [trade], rejected under old verified rules.
	// Use two independent test-only instances of actual eligible 105 epic
	// source 100160912, seeded with state copied from the two original shoulders.
	var fixtureSlots [2]uint16
	for i := range fixtureSlots {
		var src []byte
		srcSpace, srcSlot := 3, 15
		if i == 1 {
			srcSpace, srcSlot = 0, 21
		}
		ck(sqlDB.QueryRow("SELECT g.state FROM items i JOIN item_growth g ON g.item_id=i.id WHERE i.character_id=1 AND i.space=? AND i.slot=?", srcSpace, srcSlot).Scan(&src))
		for j := uint16(100); j < 176; j++ {
			var n int
			ck(sqlDB.QueryRow("SELECT (SELECT count(*) FROM items WHERE character_id=1 AND space=0 AND slot=?)+(SELECT count(*) FROM stackable_items WHERE character_id=1 AND slot=?)", j, j).Scan(&n))
			if n == 0 {
				fixtureSlots[i] = j
				break
			}
		}
		if fixtureSlots[i] == 0 {
			t.Fatal("no fixture slot")
		}
		binary.LittleEndian.PutUint16(src, fixtureSlots[i])
		binary.LittleEndian.PutUint32(src[2:], 100160912)
		res, e := sqlDB.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(1,0,?,100160912,48,?)", fixtureSlots[i], fmt.Sprintf("inherit-test-%d", i))
		ck(e)
		id, e := res.LastInsertId()
		ck(e)
		_, e = sqlDB.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,1,?,datetime('now'))", id, src)
		ck(e)
	}
	ck(sqlDB.Close())
	db, e := characters.Open(path)
	ck(e)
	defer db.Close()
	roles, e := db.List(ctx)
	ck(e)
	r := roles[0]
	if r.ID != 1 {
		t.Fatal("incorrect role")
	}
	gold, e := db.Gold(ctx, r.ID)
	ck(e)
	repair := make([]byte, 16)
	repair[0] = 3
	binary.LittleEndian.PutUint16(repair[1:], 12)
	binary.LittleEndian.PutUint16(repair[4:], slot)
	res, e := processCouponRepair567(ctx, db, r, c, eq, tickets, repair, 211)
	ck(e)
	if res.Response[0] != 1 || res.Replayed {
		t.Fatal("repair receipt")
	}
	res, e = processCouponRepair567(ctx, db, r, c, eq, tickets, repair, 211)
	ck(e)
	if !res.Replayed {
		t.Fatal("repair replay")
	}
	list, e := db.Items(ctx, r.ID)
	ck(e)
	weapon, ok := findSlotItem(list, 3, 12)
	if !ok || weapon.ID != weaponID || weapon.Durability != 48 || !bytes.Equal(weapon.State, state) {
		t.Fatal("repair modified existing core except durability", weapon.ID, weapon.Durability)
	}
	coupon, ok := findSlotItem(list, 0, slot)
	if !ok || coupon.Quantity != 1 {
		t.Fatal("coupon was not consumed once")
	}
	afterGold, e := db.Gold(ctx, r.ID)
	ck(e)
	if gold != afterGold {
		t.Fatal("coupon repair spent gold")
	}
	// Current real trade-tagged shoulder must be rejected instead of
	// copying incompatible legacy transfer rules.
	actualA, _ := findSlotItem(list, 3, 15)
	actualB, _ := findSlotItem(list, 0, 21)
	ad, _ := eq.Item(actualA.Template)
	bd, _ := eq.Item(actualB.Template)
	if rules.RequirePair(ad, bd, c) == nil {
		t.Fatal("trade-tagged 115 gear accepted")
	}
	a, ok := findSlotItem(list, 0, fixtureSlots[0])
	if !ok || a.Template != 100160912 {
		t.Fatal("inheritance source fixture")
	}
	b, ok := findSlotItem(list, 0, fixtureSlots[1])
	if !ok || b.Template != 100160912 {
		t.Fatal("inheritance target fixture")
	}
	expectedA, e := characters.ExchangeInheritanceCore567(a.State, b.State)
	ck(e)
	expectedB, e := characters.ExchangeInheritanceCore567(b.State, a.State)
	ck(e)
	req := make([]byte, 528)
	row := req[2:39]
	binary.LittleEndian.PutUint16(row, a.Slot)
	binary.LittleEndian.PutUint32(row[2:], a.Template)
	binary.LittleEndian.PutUint16(row[18:], b.Slot)
	binary.LittleEndian.PutUint32(row[20:], b.Template)
	row[31] = a.Space
	row[32] = b.Space
	result, e := processInheritance567(ctx, db, r, c, eq, rules, req, 212)
	ck(e)
	if result.Response[0] != 1 || len(result.Response) != 104 {
		t.Fatal("inherit receipt")
	}
	result, e = processInheritance567(ctx, db, r, c, eq, rules, req, 212)
	ck(e)
	if !result.Replayed {
		t.Fatal("inheritance replay")
	}
	ck(db.Close())
	db, e = characters.Open(path)
	ck(e)
	defer db.Close()
	list, e = db.Items(ctx, r.ID)
	ck(e)
	aa, ok := findSlotItem(list, a.Space, a.Slot)
	if !ok || aa.ID != a.ID || !bytes.Equal(aa.State, expectedA) {
		t.Fatal("source not restored on relog")
	}
	bb, ok := findSlotItem(list, b.Space, b.Slot)
	if !ok || bb.ID != b.ID || !bytes.Equal(bb.State, expectedB) {
		t.Fatal("target not restored on relog")
	}
	afterGold, e = db.Gold(ctx, r.ID)
	ck(e)
	if afterGold != gold-25000 {
		t.Fatal("inheritance payment not once", gold, afterGold)
	}
	weapon, ok = findSlotItem(list, 3, 12)
	if !ok || !bytes.Equal(weapon.State, state) {
		t.Fatal("unrelated imprint weapon affected")
	}
}
