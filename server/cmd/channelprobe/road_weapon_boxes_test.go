package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestRoadGearBoxes(t *testing.T) {
	path := os.Getenv("DNF_TEST_565_CACHE")
	if path == "" {
		path = filepath.Join("..", "..", "catalogs", "cn-permanent", "primeval-56515.db")
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("road PVF cache unavailable")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, err := pvf.OpenScriptCache(path)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	l, err := catalog.ImportPrimevalRoadLoot(a)
	check(err)
	road := &catalog.PrimevalRoad{Loot: l}
	if base := os.Getenv("DNF_TEST_SCRIPT_CACHE"); base != "" {
		cache, err := pvf.OpenScriptCache(base)
		check(err)
		defer cache.Close()
		cache.SetPermanentItems(true)
		lookup, err := catalog.NewPVFEquipmentLookup(cache)
		check(err)
		enchant, err := catalog.ImportOrdinaryEnchant(cache, lookup)
		check(err)
		check(enchant.BindRoadOrbs(l))
		for _, row := range []struct {
			bead, weapon, card uint32
			job                string
			profession, growth byte
		}{
			{490044462, 101040832, 10417259, "[swordman]", 0, 1},
			{490044463, 108000875, 490042303, "[priest]", 4, 1},
			{490044464, 106040840, 490042304, "[mage]", 3, 5},
		} {
			card, err := enchant.Roll(row.bead, row.weapon, 0, row.profession, row.growth, 115, row.job)
			if err != nil || card != row.card {
				t.Fatalf("road bead %d => %d: %v", row.bead, card, err)
			}
		}
	}
	for _, tc := range []struct {
		id             uint32
		count, choices int
	}{{490044342, 67, 69}, {490044345, 5, 5}} {
		box := l.Items[tc.id]
		n, choices := 0, 0
		for i, tag := range box.Source.Cells {
			c := box.Source.Cells[i:]
			if tag.Text != "[booster select category]" || len(c) < 4 || c[3].Text == "[/booster select category]" {
				continue
			}
			plan, bead, err := roadWeaponPlan(box, byte(c[1].Value), byte(c[2].Value))
			check(err)
			if l.Items[bead].Kind != "[enchant waste]" {
				t.Fatalf("missing bead %d", bead)
			}
			n++
			for _, r := range plan.groups[0].Rows {
				if uint32(r[0]) == bead {
					continue
				}
				gear := l.Items[uint32(r[0])]
				if gear.Kind != "[weapon]" || gear.MinimumLevel != 115 || gear.Durability == 0 {
					t.Fatalf("invalid weapon %d", r[0])
				}
				choices++
			}
		}
		if n != tc.count || choices != tc.choices {
			t.Fatalf("selector %d: got %d categories and %d weapons", tc.id, n, choices)
		}
	}
	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "road.db"))
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	for i, tc := range []struct {
		job, growth, cat, branch                         byte
		selector, bead, weapon, wrapper, inner, coatCard uint32
	}{
		{0, 1, 0, 0, 490044342, 490044462, 101040832, 490044343, 490044348, 10419653},
		{4, 1, 1, 0, 490044345, 490044463, 108000875, 490044346, 490044355, 10419654},
		{11, 1, 1, 0, 490044342, 490044462, 101011320, 490044343, 490044348, 10419653},
		{1, 3, 3, 2, 490044342, 490044462, 102020841, 490044343, 490044348, 10419653},
	} {
		options := make([]byte, 12)
		options[4], options[6] = 255, tc.growth
		role, err := store.Create(ctx, fmt.Sprintf("Road%d", i), tc.job, options)
		check(err)
		role.Level = 115
		grant := func(id uint32) uint16 {
			t.Helper()
			item, e := store.GrantBagItem(ctx, role.ID, fmt.Sprintf("road-test-%d", id), id, 1, 1, l.Items[id].Kind)
			check(e)
			return item.Slot
		}
		bag := func() []characters.Item { t.Helper(); items, e := store.Items(ctx, role.ID); check(e); return items }
		// C160 from the first live run. Recreate its original bag slots.
		for _, id := range []uint32{490044336, 490044340} {
			grant(id)
		}
		weaponSlot := grant(tc.selector)
		for _, id := range []uint32{490044362, 490044364, 490044365, 490044366, 490044367} {
			grant(id)
		}
		wrapperSlot := grant(tc.wrapper)
		p, err := hex.DecodeString("43000100000000002e7c351dc0c205060000000000000000")
		check(err)
		q, err := hex.DecodeString("4900010000000000")
		check(err)
		if binary.LittleEndian.Uint16(p) != weaponSlot || binary.LittleEndian.Uint16(q) != wrapperSlot {
			t.Fatal("unexpected test slot")
		}
		if i != 0 {
			p[6], p[7] = tc.cat, tc.branch
			binary.LittleEndian.PutUint32(p[8:], tc.bead)
			binary.LittleEndian.PutUint32(p[12:], tc.weapon)
		}
		before := bag()
		for _, offset := range []int{1, 2, 6, 7, 8, 12, 20} {
			bad := append([]byte(nil), p...)
			bad[offset] ^= 1
			if _, _, err := roadGearSelection(road, store, role, tc.selector, bad); err == nil || !reflect.DeepEqual(before, bag()) {
				t.Fatalf("accepted altered selector %d", offset)
			}
		}
		if tc.job == 11 {
			bad := append([]byte(nil), p...)
			binary.LittleEndian.PutUint32(bad[8:], 101031190)
			if _, _, err := roadGearSelection(road, store, role, tc.selector, bad); err == nil || !reflect.DeepEqual(before, bag()) {
				t.Fatal("accepted two weapons")
			}
		}
		_, got, err := openRoadSelection(road, store, role, tc.selector, p)
		check(err)
		if len(got) != 2 || got[0].Template != tc.bead || got[1].Template != tc.weapon {
			t.Fatalf("weapon results %+v", got)
		}
		if _, _, err = roadGearSelection(road, store, role, tc.selector, p); err == nil {
			t.Fatal("replayed selector")
		}
		_, got, err = openRoadFixed(road, store, role, binary.LittleEndian.Uint16(q), tc.wrapper)
		check(err)
		if len(got) != 1 || got[0].Template != tc.inner {
			t.Fatalf("wrapper results %+v", got)
		}
		innerSlot := got[0].Slot
		req := make([]byte, 80)
		binary.LittleEndian.PutUint16(req, innerSlot)
		binary.LittleEndian.PutUint32(req[7:], 355)
		req[63] = 1
		before = bag()
		if _, err = roadSet507(road, store, role, req, false); err == nil || !reflect.DeepEqual(before, bag()) {
			t.Fatal("equipment kit outside town")
		}
		reply, err := roadSet507(road, store, role, req, true)
		check(err)
		if len(reply) != 16 || reply[0] != 1 || binary.LittleEndian.Uint16(reply[1:]) != innerSlot || binary.LittleEndian.Uint32(reply[4:]) != 355 || binary.LittleEndian.Uint32(reply[8:]) != 1 {
			t.Fatal("incorrect road C507 response")
		}
		if _, _, err = roadGearBox(road, store, role, innerSlot, tc.inner); err == nil {
			t.Fatal("replayed gear box")
		}
		count := 0
		for _, it := range bag() {
			if it.Quantity != 0 {
				continue
			}
			count++
			if len(it.State) != 212 {
				t.Fatalf("missing equipment state %d", it.Template)
			}
			if it.Template == tc.weapon {
				if it.State[10]&31 != 12 || it.State[87] != 8 || binary.LittleEndian.Uint32(it.State[6:10]) != 29296 {
					t.Fatal("weapon upgrade, grade or forge missing")
				}
			} else if card := binary.LittleEndian.Uint32(it.State[14:]); card == 0 || (it.Template == 100051280 && card != tc.coatCard) {
				t.Fatalf("wrong card %d on %d", card, it.Template)
			}
		}
		if count != 12 {
			t.Fatalf("received %d pieces", count)
		}
		// Failure on the last piece must refund the box, even when ten
		// pieces and ten growth records have already been written.
		for j := 0; j < 10; j++ {
			_, err = store.Collect(ctx, role.ID, fmt.Sprintf("filler:%d:%d", i, j), tc.weapon, 48)
			check(err)
		}
		slot := grant(tc.inner)
		before = bag()
		if _, _, err = roadGearBox(road, store, role, slot, tc.inner); err == nil || !reflect.DeepEqual(before, bag()) {
			t.Fatal("partially committed full-bag equipment pack")
		}
	}
}
