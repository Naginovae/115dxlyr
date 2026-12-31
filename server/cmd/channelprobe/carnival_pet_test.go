package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestCarnivalPetSelection(t *testing.T) {
	src := testSelectionSource(t)
	if path := os.Getenv("DNF_TEST_SCRIPT_CACHE"); path != "" {
		base, err := pvf.OpenScriptCache(path)
		if err != nil {
			t.Fatal(err)
		}
		defer base.Close()
		base.SetPermanentItems(true)
		src.equipment, err = catalog.NewPVFEquipmentLookup(base)
		if err != nil {
			t.Fatal(err)
		}
		src.tickets, err = catalog.ImportUpgradeTicketCatalog(base)
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "local-activities-56515.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	g := catalog.Gameplay{Items: map[uint32]catalog.Item{}}
	if _, err = catalog.BindLocalActivityItems(a, &g, src.tickets, src.equipment); err != nil {
		t.Fatal(err)
	}
	box, ok := src.tickets.StackableDef(490044386)
	if !ok {
		t.Fatal("missing activity pet selector")
	}
	if _, err = parseSingleSelection(box.Source); err == nil {
		t.Fatal("pet through normal selector")
	}
	plan, err := carnivalPetSelection(box)
	if err != nil {
		t.Fatal(err)
	}
	store, role, slot := ceraPackageBuyer(t, box.ID)
	if _, err = store.GrantBagItem(t.Context(), role, "rest", box.ID, 70, 0, box.Kind); err != nil {
		t.Fatal(err)
	}
	p := make([]byte, 16)
	p[2] = 1
	binary.LittleEndian.PutUint16(p, slot)
	open := func() error {
		_, _, e := openCarnivalPet(store, characters.Role{ID: role, Level: 115}, p, box, src.index, src.equipment)
		return e
	}
	binary.LittleEndian.PutUint32(p[8:], 400991489)
	if open() == nil {
		t.Fatal("wrong group")
	}
	for _, g := range plan.groups {
		p[6] = g.Category
		for _, r := range g.Rows {
			binary.LittleEndian.PutUint32(p[8:], uint32(r[0]))
			if err = open(); err != nil {
				t.Fatal(r[0], err)
			}
		}
	}
	if open() == nil {
		t.Fatal("replay")
	}
	items, err := store.Items(t.Context(), role)
	if err != nil || len(items) != 71 {
		t.Fatal(len(items), err)
	}
	for _, item := range items {
		if item.Space != 7 || item.Creature == nil || item.Creature.Key == 0 || item.Creature.Name == "" {
			t.Fatal(item)
		}
	}
	if _, err = creatureSnapshot(items); err != nil {
		t.Fatal(err)
	}
	if err = store.MoveCreature(t.Context(), role, characters.BagMove{FromSpace: 7, FromSlot: items[0].Slot, FromID: items[0].Template, ToSpace: 3, ToSlot: 26}, src.equipment.Item); err != nil {
		t.Fatal(err)
	}
	active, err := store.ActiveCreature(t.Context(), role)
	if err != nil || active.Creature == nil || active.Creature.Key != items[0].Creature.Key {
		t.Fatal("active pet", err)
	}
}
