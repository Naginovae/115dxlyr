package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"testing"
)

func TestOddActorDetail567EquipAndUnequipAtomicRefresh(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "odd.sqlite")
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(ctx, "Odd", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	def := catalog.Item{ID: 400410181, Kind: "[odd]", Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[mounting slot]"}, {Type: 6, Text: "[real]"}, {Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[all]"}}}}
	lookup := func(id uint32) (catalog.Item, bool) { return def, id == def.ID }
	s.EnableOddInventoryCompatibility(lookup, func(byte) string { return "[swordman]" })
	oldLookup, oldEnabled := itemByTemplate, oddActorDetailEnabled567
	itemByTemplate, oddActorDetailEnabled567 = lookup, true
	t.Cleanup(func() { itemByTemplate, oddActorDetailEnabled567 = oldLookup, oldEnabled })
	item, e := s.Collect(ctx, r.ID, "csharp-migration:odd-test", def.ID, 0)
	if e != nil {
		t.Fatal(e)
	}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], def.ID)
	raw[128] = 4
	raw[129] = 20
	raw[130] = 24
	raw[143] = 7
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec(`UPDATE items SET space=47,slot=0 WHERE id=?`, item.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,'test')`, item.ID, r.ID, raw); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.EnableOddInventoryCompatibility(lookup, func(byte) string { return "[swordman]" })
	base, e := gamewire.UserInfoAddition565(uint16(r.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if e != nil {
		t.Fatal(e)
	}
	refresh := func(items []characters.Item) (entryPacket, error) {
		b, e := equipmentDetailBody(base, r.ID, items, [2][]gamewire.Skill{}, 0)
		return entryPacket{"odd_actor_detail_refreshed", 0, 2, b}, e
	}
	move := characters.BagMove{FromSpace: 47, FromSlot: 0, FromID: def.ID, ToSpace: 47, ToSlot: 200}
	if _, e = moveOddInventory567(s, r.ID, move, func([]characters.Item) (entryPacket, error) { return entryPacket{}, fmt.Errorf("preview rejected") }); e == nil {
		t.Fatal("failed preview committed")
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil || len(items) != 1 || items[0].Slot != 0 {
		t.Fatal(items, e)
	}
	packets, e := moveOddInventory567(s, r.ID, move, refresh)
	if e != nil || len(packets) != 3 || packets[0].ID != 19 || packets[1].ID != 13 || packets[2].ID != 2 {
		t.Fatal(packets, e)
	}
	at := 359 + 1 + 13
	detail := packets[2].Body
	if detail[at] != 1 || detail[at+1] != 200 || binary.LittleEndian.Uint32(detail[at+2:]) != def.ID || !bytes.Equal(detail[at+6:at+22], raw[128:144]) {
		t.Fatal("wrong worn odd bytes")
	}
	items, e = s.Items(ctx, r.ID)
	if e != nil || len(items) != 1 || items[0].ID != item.ID || items[0].Slot != 200 || !bytes.Equal(items[0].State, raw) {
		t.Fatal(items, e)
	}
	later, e := equipmentDetailBody(base, r.ID, items, [2][]gamewire.Skill{}, 0)
	if e != nil || !bytes.Equal(later, detail) {
		t.Fatal("later actor refresh lost odd rows", e)
	}
	move.FromSlot, move.ToSlot = 200, 0
	packets, e = moveOddInventory567(s, r.ID, move, refresh)
	if e != nil || len(packets) != 3 || packets[2].Body[at] != 0 || len(packets[2].Body) != len(base) {
		t.Fatal("unequip actor data not cleared", e)
	}
}
