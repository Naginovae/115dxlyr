package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"fmt"
	"reflect"
	"testing"
)

func TestHeldBoostersNative(t *testing.T) {
	src := heldSelectionTestSource(t)
	for _, tc := range []struct {
		id, a, b, n uint32
		existing    bool
	}{
		{490043208, 490043207, 490043202, 1, false},
		{490043438, 490043425, 490043319, 10, true},
		{490709028, 490709029, 490709030, 1, false},
	} {
		t.Run(fmt.Sprint(tc.id), func(t *testing.T) {
			box, ok := src.tickets.StackableDef(tc.id)
			if !ok {
				t.Fatal("missing native box")
			}
			if tc.existing {
				if _, e := catalog.ActivityBoosterGroups(box.Source); e != nil {
					t.Fatal("existing activity route unsupported", e)
				}
			} else if !storeBooster(tc.id) {
				t.Fatal("new package not routed")
			}
			store, id, slot := ceraPackageBuyer(t, tc.id)
			role := characters.Role{ID: id, Level: 115, Profession: 0, Growth: 1}
			open := func(r characters.Role, n uint32) ([]characters.BoosterGranted, error) {
				if tc.existing {
					_, v, e := openActivityBox(store, r, slot, n, box, src.tickets)
					return v, e
				}
				_, v, e := openStoreBooster(store, r, slot, tc.id, n, src.tickets)
				return v, e
			}
			before, _ := store.Items(t.Context(), id)
			if _, e := open(role, 2); e == nil {
				t.Fatal("insufficient stack accepted")
			}
			if tc.id == 490709028 {
				r := role
				r.Profession = 1
				if _, e := open(r, 1); e == nil {
					t.Fatal("wrong job accepted")
				}
			}
			after, e := store.Items(t.Context(), id)
			if e != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("invalid package changed inventory", e)
			}
			got, e := open(role, 1)
			if e != nil || len(got) != 2 || got[0].Template != tc.a || got[0].Count != 1 || got[1].Template != tc.b || got[1].Count != tc.n {
				t.Fatal("wrong native grant", got, e)
			}
			if _, e = open(role, 1); e == nil {
				t.Fatal("depleted package replay accepted")
			}
		})
	}
}

func TestHeldOathBoosterNative(t *testing.T) {
	src := heldSelectionTestSource(t)
	store, id, slot := ceraPackageBuyer(t, 10417785)
	role := characters.Role{ID: id, Level: 115, Profession: 0, Growth: 1}
	if _, e := store.GrantBagItem(t.Context(), id, "more-oath-boxes", 10417785, 12, 0, "[booster]"); e != nil {
		t.Fatal(e)
	}
	before, _ := store.Items(t.Context(), id)
	if _, _, e := openStoreBooster(store, role, slot, 10417785, 2, src.tickets); e == nil {
		t.Fatal("multi-open accepted")
	}
	after, _ := store.Items(t.Context(), id)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("invalid multi-open altered inventory")
	}
	seen := map[uint32]bool{}
	for i := 0; i < 13; i++ {
		_, got, e := openStoreBooster(store, role, slot, 10417785, 1, src.tickets)
		if e != nil || len(got) != 1 || got[0].Count != 1 {
			t.Fatal("oath box", i, got, e)
		}
		result := got[0].Template
		if i == 12 {
			if result != 10419540 {
				t.Fatal("wrong fallback", result)
			}
			continue
		}
		if seen[result] {
			t.Fatal("duplicated oath", result)
		}
		seen[result] = true
		def, e := src.tickets.EquipmentRule(result)
		if e != nil || def.Type != "[oath]" || def.Rarity != 3 || def.MinimumLevel != 115 {
			t.Fatal("wrong oath template", def, e)
		}
	}
	if len(seen) != 12 {
		t.Fatal("incomplete pool", seen)
	}
	if _, _, e := openStoreBooster(store, role, slot, 10417785, 1, src.tickets); e == nil {
		t.Fatal("depleted oath package accepted")
	}
}
