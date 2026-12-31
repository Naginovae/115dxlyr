package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestPrimevalRoadPassAndBoxes(t *testing.T) {
	path := os.Getenv("DNF_TEST_565_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_565_CACHE for the original road packages")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(path)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	l, err := catalog.ImportPrimevalRoadLoot(a)
	check(err)
	road := &catalog.PrimevalRoad{Loot: l}
	for _, category := range []byte{0, 1} {
		ref, town := navigationSession(t)
		store, role := ref.Store, town.Role
		role.Level = 115
		grant := func(id uint32) characters.Item {
			t.Helper()
			it, err := store.GrantBagItem(ctx, role.ID, fmt.Sprintf("test-road-package-%d", id), id, 1, 1, l.Items[id].Kind)
			check(err)
			return it
		}
		bag := func() []characters.Item {
			t.Helper()
			rows, err := store.Items(ctx, role.ID)
			check(err)
			return rows
		}
		slot := func(id uint32) uint16 {
			t.Helper()
			for _, it := range bag() {
				if it.Template == id && it.Quantity > 0 {
					return it.Slot
				}
			}
			t.Fatalf("missing %d", id)
			return 0
		}
		open := func(id uint32, n int) {
			t.Helper()
			s := slot(id)
			_, rewards, err := openRoadPackage(road, store, role.ID, s, id)
			check(err)
			if len(rewards) != n {
				t.Fatalf("got %d rewards from %d", len(rewards), id)
			}
			old := bag()
			if _, _, err := openRoadPackage(road, store, role.ID, s, id); err == nil || !reflect.DeepEqual(old, bag()) {
				t.Fatalf("duplicate open %d", id)
			}
		}
		if category == 0 {
			c := grant(catalog.RoadReturnCoupon)
			old := bag()
			ref.Gameplay = &catalog.Gameplay{Items: l.Items}
			use := make([]byte, 16)
			binary.LittleEndian.PutUint16(use, c.Slot)
			binary.LittleEndian.PutUint32(use[7:], c.Template)
			if _, err := ref.UseStackable(use); err == nil || !reflect.DeepEqual(old, bag()) {
				t.Fatal("exchange coupon consumed as dungeon medicine")
			}
			if _, _, err := openRoadPackage(road, store, role.ID, c.Slot, c.Template); err == nil || !reflect.DeepEqual(old, bag()) {
				t.Fatal("exchange without a pass consumed the coupon")
			}
			_, err = store.ConsumeStackable(ctx, role.ID, c.Slot, c.Template)
			check(err)
		}
		grant(490044335)
		open(490044335, 2)
		open(490044336, 2)
		slot(catalog.RoadUnlimitedPass)
		open(catalog.RoadReturnCoupon, 1)
		for _, it := range bag() {
			if it.Template == catalog.RoadUnlimitedPass || it.Template == catalog.RoadReturnCoupon {
				t.Fatal("exchange duplicated inputs")
			}
		}
		open(catalog.RoadReturnedBox, 1)
		slot(catalog.RoadUnlimitedPass)
		open(490044339, 4)
		open(490044363, 4)
		p := make([]byte, 24)
		binary.LittleEndian.PutUint16(p, slot(catalog.RoadEquipmentChoice))
		p[2], p[6] = 1, category
		first := uint32(490044342) + 3*uint32(category)
		for j := range 3 {
			binary.LittleEndian.PutUint32(p[8+4*j:], first+uint32(j))
		}
		for _, badID := range []uint32{first + 1, 490044342 + 3*uint32(1-category), catalog.RoadUnlimitedPass} {
			bad := append([]byte(nil), p...)
			binary.LittleEndian.PutUint32(bad[8:], badID)
			old := bag()
			if _, _, err := openRoadSelection(road, store, role, catalog.RoadEquipmentChoice, bad); err == nil || !reflect.DeepEqual(old, bag()) {
				t.Fatalf("invalid selection accepted %d", badID)
			}
		}
		_, rewards, err := openRoadSelection(road, store, role, catalog.RoadEquipmentChoice, p)
		check(err)
		if len(rewards) != 3 {
			t.Fatal(rewards)
		}
		for i := range 3 {
			slot(first + uint32(i))
		}
	}
}

func TestPrimevalRoadLateBranchNotRetry(t *testing.T) {
	b := make([]byte, 128)
	if _, err := orderOption(45, b, catalog.PrimevalRoadDungeonID); err == nil {
		t.Fatal("late return to the main room accepted as paid retry")
	}
	for i := range 12 {
		b[0], b[1] = byte(i%6), byte(1+i/6)
		if _, err := orderOption(45, b, catalog.PrimevalRoadDungeonID); err == nil {
			t.Fatalf("branch %d accepted as paid retry", i)
		}
	}
	if _, err := orderOption(45, b, 100005014); err != nil {
		t.Fatal(err)
	}
}
