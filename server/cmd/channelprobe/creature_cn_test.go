package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestCreatureDeliveryToTownAndRelogin(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires CN script cache")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	oldItem, oldFame := itemByTemplate, fameByTemplate
	defer func() { itemByTemplate, fameByTemplate = oldItem, oldFame }()
	itemByTemplate = eq.Item
	fameByTemplate = func(template uint32) (uint32, error) { return (catalog.Gameplay{}).EquipmentFame(template, eq) }
	lst, e := a.Tokens("list/creature.lst")
	if e != nil {
		t.Fatal(e)
	}
	ids, e := catalog.IndexedPaths(lst)
	if e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db := filepath.Join(t.TempDir(), "pet.sqlite")
	open := func() *characters.Store {
		s, e := characters.Open(db, characters.Policy{InitialFatigue: 156})
		check(e)
		check(configureCreatureGrowth(s, a))
		for _, f := range []func(context.Context) error{s.OpenGameplay, s.OpenAdmin, s.OpenQuestsAndWallets} {
			check(f(ctx))
		}
		return s
	}
	store := open()
	defer func() { store.Close() }()
	role, e := store.Create(ctx, "宠物验证", 11, []byte{0, 0, 0, 0, 255, 0, 1, 0, 0, 0, 0, 0})
	check(e)
	empty, e := creatureSnapshot([]characters.Item{{Space: 3, Slot: 12, Template: 10}})
	check(e)
	if len(empty) != 0 {
		t.Fatal("unrelated inventory produced pet packets")
	}
	// Use the same V5 mail transaction as the tool, but request just the six
	// direct grants. Check species and growth bounds in the actual CN catalog.
	var gifts []characters.V5Gift
	for _, id := range []uint32{400991307, 400991371, 400990817, 400970050, 400960049, 400950045} {
		v, ok := eq.Item(id)
		if !ok || !characters.SupportedCreature(id, v.Kind) {
			t.Fatal(id)
		}
		if v.Kind == "[creature]" {
			typ := catalog.SectionTokens(v.Source, "[sub type]")
			species := catalog.SectionTokens(v.Source, "[creature species]")
			if len(typ) != 1 || typ[0].Value != 0 || len(species) != 1 {
				t.Fatal("not a hatched pet", id)
			}
			s, e := catalog.ReadScript(a, ids[uint32(species[0].Value)])
			check(e)
			start, maxLevel := catalog.SectionTokens(s, "[start level]"), catalog.SectionTokens(s, "[max level]")
			if len(start) != 1 || start[0].Value != 1 || len(maxLevel) != 1 || maxLevel[0].Value != 50 {
				t.Fatal(id, start, maxLevel)
			}
		}
		gifts = append(gifts, characters.V5Gift{Template: id, Count: 1})
	}
	assets, e := characters.ResolveV5Gifts(a, gifts, 13, false)
	check(e)
	check(store.OpenMail(ctx))
	_, e = store.SendV5Mail(ctx, role.ID, "test-pet-entry", assets)
	check(e)
	items, e := store.Items(ctx, role.ID)
	check(e)
	snapshot, e := creatureSnapshot(items)
	check(e)
	if len(snapshot) != 2 || snapshot[0].ID != 105 || snapshot[0].Body[0] != 3 || snapshot[1].ID != 13 || snapshot[1].Body[0] != 7 || len(snapshot[1].Body) != 3+212*6 {
		t.Fatal("bad initial creature snapshot")
	}
	base, e := gamewire.UserInfoAddition565(uint16(role.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480})
	check(e)
	var trees [2][]gamewire.Skill
	wear := func(m characters.BagMove, wantFame uint32, active bool) {
		t.Helper()
		out, fame, committed, e := moveCreatureCN(store, role, m, base, trees)
		check(e)
		if !committed || fame != wantFame || len(out) < 6 || out[0].ID != 19 || out[0].Kind != 1 || out[1].ID != 14 || out[2].ID != 14 ||
			!gamewire.IsEntry565ActorBasic(out[3].Body) || !gamewire.IsEntry565ActorDetail(out[4].Body) || out[5].ID != 14 ||
			binary.LittleEndian.Uint32(out[4].Body[26:]) != wantFame || (out[len(out)-1].ID == 102) != active {
			t.Fatalf("incorrect refresh fame=%d, packets=%d for %+v", fame, len(out), m)
		}
	}
	wear(characters.BagMove{FromSpace: 7, FromSlot: 0, FromID: 400991307, Amount: 1, ToSpace: 3, ToSlot: 26}, 2600, true)
	wear(characters.BagMove{FromSpace: 7, FromSlot: 322, FromID: 400950045, ToSpace: 3, ToSlot: 27}, 3000, true)
	wear(characters.BagMove{FromSpace: 7, FromSlot: 321, FromID: 400960049, ToSpace: 3, ToSlot: 28}, 3500, true)
	wear(characters.BagMove{FromSpace: 7, FromSlot: 320, FromID: 400970050, ToSpace: 3, ToSlot: 29}, 4000, true)
	wear(characters.BagMove{FromSpace: 7, FromSlot: 1, FromID: 400991371, ToSpace: 3, ToSlot: 26, ToID: 400991307}, 3420, true)
	for i := 0; i < 2; i++ {
		_, _, charged, e := store.SpendFatigue(ctx, role.ID, "room-growth", 2)
		check(e)
		if charged != (i == 0) {
			t.Fatal("unexpected fatigue replay", charged)
		}
	}
	check(store.Close())
	store = open()
	b, e := activeCreatureGrowth(store, role.ID)
	check(e)
	if len(b) != 16 || b[0] != 2 || binary.LittleEndian.Uint32(b[2:]) != 2 {
		t.Fatalf("incorrect creature xp after relogin %x", b)
	}
	items, e = store.Items(ctx, role.ID)
	check(e)
	role.Worn = items
	if _, e = characters.List([]characters.Role{role}); e != nil {
		t.Fatal(e)
	}
	snapshot, e = creatureSnapshot(items)
	check(e)
	if len(snapshot) != 2 || snapshot[0].Body[0] != 3 || len(snapshot[1].Body) != 3+212*2 {
		t.Fatal("bad creature snapshot after relogin")
	}
	plan := []entryPacket{{Name: "actor_detail", ID: 2, Body: base}}
	_, e = withEntryEquipmentCN(plan, role.ID, items, trees, 0)
	check(e)
	if plan[0].Body[gamewire.ActorDetail565EquipmentOffset] != 4 || binary.LittleEndian.Uint32(plan[0].Body[26:]) != 3420 {
		t.Fatal("worn pet stats missing")
	}
	wear(characters.BagMove{FromSpace: 7, FromSlot: 0, ToSpace: 3, ToSlot: 26, ToID: 400991371}, 1400, false)
	b, e = activeCreatureGrowth(store, role.ID)
	check(e)
	if len(b) != 0 {
		t.Fatal("unequipped pet still active")
	}
}
