package main

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestMiracleNoteVillage(t *testing.T) {
	s := &world.Session{Catalog: &catalog.WorldCatalog{Areas: map[string]catalog.WorldArea{"38/0": {}, "38/1": {SeriaReturnWarp: true}}}, Position: characters.Position{Town: 38}}
	if !miracleVillage(s) {
		t.Fatal("ordinary village not recognized")
	}
	s.Transient = true
	if miracleVillage(s) {
		t.Fatal("temporary channel treated as town")
	}
	s.Transient = false
	s.Position.Area = 1
	if miracleVillage(s) {
		t.Fatal("Seria room treated as town")
	}
	s.Position.Area = 2
	if miracleVillage(s) {
		t.Fatal("unrecognized area treated as town")
	}
}

func TestMiracleNoteSelections(t *testing.T) {
	base := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if base == "" {
		t.Skip("requires CN script cache")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(filepath.Dir(base), "items.db"))+"?mode=ro")
	check(err)
	defer db.Close()
	a, err := pvf.OpenScriptCache(base)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	eq, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	for _, id := range []uint32{490041636, 490041640, 490041686, 490041700, 490041701, 490041702} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			def, ok := tickets.StackableDef(id)
			if !ok {
				t.Fatal("missing", id)
			}
			plan, err := parseSelectionFor(def.Source, id)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, g := range plan.groups {
				for _, row := range g.Rows {
					want := uint32(row[0])
					store, role, slot := ceraPackageBuyer(t, id)
					p := make([]byte, 16)
					binary.LittleEndian.PutUint16(p, slot)
					p[2], p[6], p[7] = 1, g.Category, g.Subcategory
					open := func(enabled, village bool) ([]characters.BoosterGranted, error) {
						_, grants, e := openSingleSelection(store, characters.Role{ID: role, Level: 115}, id, p, db, tickets, eq, enabled, village)
						return grants, e
					}
					if !isSingleSelection(p, def, true) {
						t.Fatal("not dispatched")
					}
					binary.LittleEndian.PutUint32(p[8:], 400330860)
					if _, e := open(true, true); e == nil {
						t.Fatal("accepted invalid reward")
					}
					binary.LittleEndian.PutUint32(p[8:], want)
					if _, e := open(false, true); e == nil {
						t.Fatal("not gated")
					}
					if id == 490041686 {
						if _, e := open(true, false); e == nil {
							t.Fatal("accepted outside village")
						}
					}
					granted, e := open(true, true)
					if e != nil || len(granted) != 1 || granted[0].Template != want {
						t.Fatalf("choice %d -> %d: %v %+v", g.Category, want, e, granted)
					}
					if _, e = open(true, true); e == nil {
						t.Fatal("opened twice")
					}
					items, e := store.Items(t.Context(), role)
					if e != nil || len(items) != 1 || items[0].Template != want {
						t.Fatal("bad placement", e, items)
					}
					item := items[0]
					switch id {
					case 490041636:
						if item.Space != 1 {
							t.Fatal("hat in wrong bag")
						}
					case 490041640:
						if item.Space != 0 {
							t.Fatal("title in wrong bag")
						}
					case 490041686:
						if item.Space != 0 || len(item.State) != 212 || item.State[123]&128 == 0 {
							t.Fatal("bound soul missing")
						}
					default:
						if item.Space != 7 || item.Slot != 320 {
							t.Fatal("artifact in wrong bag", item)
						}
						if _, e = gamewire.CreatureInventory(items); e != nil {
							t.Fatal(e)
						}
						e = store.MoveCreature(t.Context(), role, characters.BagMove{FromSpace: 7, FromSlot: item.Slot, FromID: want, ToSpace: 3, ToSlot: 27 + uint16(id-490041700)}, eq.Item)
						if e != nil {
							t.Fatal("equip artifact", e)
						}
					}
					n++
				}
			}
			t.Log("choices", n)
		})
	}
}
