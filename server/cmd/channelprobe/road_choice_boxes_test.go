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

func TestRoadTrioBoxes(t *testing.T) {
	path := os.Getenv("DNF_TEST_565_CACHE")
	if path == "" {
		path = filepath.Join("..", "..", "catalogs", "cn-permanent", "primeval-56515.db")
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("road PVF cache unavailable")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(path)
	check(err)
	defer a.Close()
	loot, err := catalog.ImportPrimevalRoadLoot(a)
	check(err)
	road := &catalog.PrimevalRoad{Loot: loot}
	const selector, support, bundle = 490044344, 490044347, 490044362
	// Empty profession cells are not choices. Every other cell must
	// support all four variants even when only one is recommended.
	enabled := 0
	for category := byte(0); category < 18; category++ {
		for branch := byte(0); branch < 5; branch++ {
			if plan, e := roadTrioPlan(loot.Items[selector], category, branch); e == nil {
				if len(plan.groups[0].Rows) != 4 {
					t.Fatal("missing artifacts")
				}
				enabled++
			}
		}
	}
	if enabled != 67 {
		t.Fatalf("found %d selectable jobs", enabled)
	}
	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "road-choice.db"))
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	role, err := store.Create(ctx, "RoadTrio", 0, []byte{0, 0, 0, 0, 255, 0, 1, 0, 0, 0, 0, 0})
	check(err)
	seq := 0
	give := func(id uint32) uint16 {
		t.Helper()
		seq++
		row, e := store.GrantBagItem(ctx, role.ID, fmt.Sprintf("give:%d", seq), id, 1, 1, loot.Items[id].Kind)
		check(e)
		return row.Slot
	}
	bag := func() []characters.Item {
		t.Helper()
		items, e := store.Items(ctx, role.ID)
		check(e)
		return items
	}
	for _, id := range []uint32{490044336, 490044340, 490044342} {
		give(id)
	}
	bundleSlot := give(bundle)
	for _, id := range []uint32{490044364, 490044365, 490044366, 490044367, 490044343} {
		give(id)
	}
	choiceSlot := give(selector)
	p, err := hex.DecodeString("440001000000000076a5e6177a91dc1731c9ef1700000000")
	check(err)
	q, err := hex.DecodeString("4a00010000000000c67b351d00000000")
	check(err)
	if binary.LittleEndian.Uint16(p) != bundleSlot || binary.LittleEndian.Uint16(q) != choiceSlot {
		t.Fatal("unexpected captured slots")
	}
	open := func(id uint32, req []byte, want ...uint32) []characters.BoosterGranted {
		t.Helper()
		_, grants, e := openRoadSelection(road, store, role, id, req)
		check(e)
		if len(grants) != len(want) {
			t.Fatalf("bad grant count for %d: %+v", id, grants)
		}
		for i, g := range grants {
			if g.Template != want[i] || g.Count != 1 {
				t.Fatalf("unexpected grant %+v", g)
			}
		}
		if _, _, e = roadTrioSelection(road, store, role, id, req); e == nil {
			t.Fatal("replayed selector")
		}
		return grants
	}
	for _, req := range [][]byte{p, q} {
		id := uint32(bundle)
		if len(req) == 16 {
			id = selector
		}
		before := bag()
		for _, i := range []int{1, 2, 6, 7, 9, len(req) - 1} {
			bad := append([]byte(nil), req...)
			bad[i] = 0xff
			if _, _, e := roadTrioSelection(road, store, role, id, bad); e == nil || !reflect.DeepEqual(before, bag()) {
				t.Fatalf("accepted altered request %d at %d", id, i)
			}
		}
	}
	bad := append([]byte(nil), p...)
	copy(bad[8:12], bad[12:16])
	if _, _, err = roadTrioSelection(road, store, role, bundle, bad); err == nil {
		t.Fatal("duplicate reward")
	}
	open(bundle, p, 400991606, 400331130, 401590577)
	found := 0
	for _, it := range bag() {
		switch it.Template {
		case 400991606:
			if it.Space != characters.CreatureSpace || it.Creature == nil || it.Creature.Level != 1 {
				t.Fatal("missing hatched creature")
			}
		case 400331130:
			if it.Space != 0 || it.Quantity != 0 {
				t.Fatal("title outside equipment bag")
			}
		case 401590577:
			if it.Space != 1 {
				t.Fatal("aura outside avatar bag")
			}
		default:
			continue
		}
		found++
	}
	if found != 3 {
		t.Fatalf("received %d bundle items", found)
	}
	pets, err := creatureSnapshot(bag())
	check(err)
	if len(pets) < 2 || pets[0].ID != 105 || pets[len(pets)-1].ID != 13 {
		t.Fatal("missing pet list or inventory after mixed rewards")
	}
	for n := uint32(0); n < 4; n++ {
		id := 490044358 + n
		if n != 0 {
			binary.LittleEndian.PutUint16(q, give(selector))
			binary.LittleEndian.PutUint32(q[8:], id)
		}
		box := open(selector, q, id)[0]
		_, artifacts, e := openRoadFixed(road, store, role, box.Slot, id)
		check(e)
		want := [3]uint32{400950047 + n, 400960044 + n, 400970049}
		if len(artifacts) != 3 {
			t.Fatalf("missing artifacts %+v", artifacts)
		}
		for j, g := range artifacts {
			if g.Template != want[j] || g.Count != 1 || g.Slot < 320 || g.Slot > 375 {
				t.Fatalf("wrong artifact %+v", g)
			}
		}
		if _, _, e = roadTrioBox(road, store, role, box.Slot, id); e == nil {
			t.Fatal("replayed artifact box")
		}
	}
	binary.LittleEndian.PutUint16(p, give(support))
	for i, id := range []uint32{400950051, 400960048, 400970049} {
		binary.LittleEndian.PutUint32(p[8+4*i:], id)
	}
	open(support, p, 400950051, 400960048, 400970049)
	// 15 slots occupied. Fill to 54/56, so the third grant must roll
	// back the first two and leave the source box intact.
	for i := 0; i < 13; i++ {
		slot := give(490044358)
		_, _, e := roadTrioBox(road, store, role, slot, 490044358)
		check(e)
	}
	slot := give(490044358)
	before := bag()
	if _, _, err = roadTrioBox(road, store, role, slot, 490044358); err == nil || !reflect.DeepEqual(before, bag()) {
		t.Fatal("partial grant in full artifact bag")
	}
}
