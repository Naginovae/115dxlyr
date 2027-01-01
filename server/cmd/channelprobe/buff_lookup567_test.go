package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestBuffSourceLookup567PrefersAuthoredDefinition(t *testing.T) {
	lookup := buffSourceLookup567(
		func(id uint32) (catalog.Item, bool) {
			return catalog.Item{ID: id, Kind: "[coat avatar]", MinimumLevel: 1}, id == 1
		},
		func(id uint32) (catalog.Item, bool) {
			return catalog.Item{ID: id, Kind: "[weapon]"}, id == 1 || id == 2
		},
	)
	if i, ok := lookup(1); !ok || i.Kind != "[coat avatar]" || i.MinimumLevel != 1 {
		t.Fatal(i, ok)
	}
	if i, ok := lookup(2); !ok || i.Kind != "[weapon]" {
		t.Fatal(i, ok)
	}
	if _, ok := lookup(3); ok {
		t.Fatal("invented item")
	}
}

func TestBuffSourceLookup567RealCeraCoat(t *testing.T) {
	path, shopPath := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_BUFF_CERA")
	if path == "" || shopPath == "" {
		t.Skip("requires formal script cache and cera catalog")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := catalog.ImportBuffSwap(a)
	if e != nil {
		t.Fatal(e)
	}
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(shopPath)
	if e != nil {
		t.Fatal(e)
	}
	var shop catalog.CeraShop
	if e = json.Unmarshal(raw, &shop); e != nil {
		t.Fatal(e)
	}
	const template = 101500863
	resolver := catalog.NewItemResolver(catalog.Gameplay{}, nil, shop)
	old, ok := resolver.Item(template)
	if !ok || old.Kind != "[coat avatar]" || len(old.Source.Cells) != 0 {
		t.Fatal("actual cera lookup not reproduced", old, ok)
	}
	source, ok := eq.Item(template)
	if !ok || source.Kind != "[coat avatar]" || source.MinimumLevel != 1 ||
		!packageMatchesJob(source.Source, "[usable job]", "[swordman]") ||
		c.Locked("[swordman]", 1, 3, 38, source.Kind) {
		t.Fatal("actual native garment not eligible")
	}
	state := make([]byte, 212)
	binary.LittleEndian.PutUint32(state[2:6], template)
	// The migrated actual item ID 135 is held at avatar inventory space1/slot1.
	item := characters.Item{ID: 135, Space: 1, Slot: 1, Template: template, State: state}
	r := characters.Role{ID: 1, Level: 115, Growth: 1, Awakening: 3}
	skilltree := []gamewire.Skill{{ID: 38, Level: 1}}
	p0 := makeBuffPolicy(r, catalog.Profession{Job: "[swordman]"}, skilltree, c, resolver.Item)
	p1 := makeBuffPolicy(r, catalog.Profession{Job: "[swordman]"}, skilltree, c, buffSourceLookup567(eq.Item, resolver.Item))
	if !p1.Skill(38) || p0.Item(38, 3, item, 255, 264) || !p1.Item(38, 3, item, 255, 264) {
		t.Fatal("real legal cera avatar not recovered without relaxation")
	}
	if p1.Item(38, 4, item, 255, 264) {
		t.Fatal("wrong avatar slot accepted")
	}
	other := makeBuffPolicy(r, catalog.Profession{Job: "[fighter]"}, skilltree, c, buffSourceLookup567(eq.Item, resolver.Item))
	if other.Item(38, 3, item, 255, 264) {
		t.Fatal("wrong profession accepted")
	}
	item.Space = 2
	if p1.Item(38, 3, item, 255, 264) {
		t.Fatal("wrong storage space accepted")
	}
}
