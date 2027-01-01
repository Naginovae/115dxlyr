package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestUnlimitedStatPotion567RealPVF(t *testing.T) {
	root := os.Getenv("DNF_TEST_CATALOG_DIR")
	if root == "" {
		t.Skip("real PVF cache not configured")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(root, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	c, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	s, role := shopMedicineStore(t)
	ctx := t.Context()
	tests := []struct {
		id, group, duration uint32
		stat                string
		value               int32
		count               int
	}{{490036340, 14, 60000, "physical attack bonus", 15, 2}, {490026179, 13, 1800000, "skill cool time compound", -20, 1}, {490712777, 62, 300000, "hp max", 1500, 5}, {490712776, 14, 60000, "physical attack bonus", 12, 2}}
	for i, tc := range tests {
		r, ok, e := c.UnlimitedStatPotion567(tc.id)
		if !ok || e != nil || r.Group != tc.group || r.DurationMS != tc.duration || r.CooldownMS != tc.duration || len(r.Changes) != tc.count || r.Changes[0].Stat != tc.stat || r.Changes[0].Amount != tc.value {
			t.Fatalf("%d: %+v %v %v", tc.id, r, ok, e)
		}
		item, e := s.GrantBagItem(ctx, role, "unlimited-native-"+tc.stat+string(rune(i)), tc.id, 1, 1, "[unlimited waste]")
		if e != nil {
			t.Fatal(e)
		}
		slot := uint16(3 + i)
		lookup := func(id uint32) (catalog.Item, bool) {
			return catalog.Item{ID: id, Kind: "[unlimited waste]", Stackable: true, StackLimit: 1}, id == tc.id
		}
		if _, e = s.MoveBagSlotsWith(ctx, role, item.Slot, slot, tc.id, 0, 1, lookup); e != nil {
			t.Fatal(e)
		}
		p := shopMedicine44(slot, tc.id)
		binary.LittleEndian.PutUint32(p[3:], 0x1234)
		state := medicineSession{}
		seq := uint16(i + 1)
		if _, handled, e := handleUnlimitedStatPotion567(s, role, c, p, false, &state, seq); !handled || e == nil {
			t.Fatal("unready scene allowed")
		}
		if _, handled, e := handleUnlimitedStatPotion567(s, role, c, shopMedicine44(65, tc.id), true, &state, seq); !handled || e == nil {
			t.Fatal("non-quick slot allowed")
		}
		out, handled, e := handleUnlimitedStatPotion567(s, role, c, p, true, &state, seq)
		if !handled || e != nil || len(out) != 2 || out[0].ID != 44 || !bytes.Equal(out[0].Body[:12], append([]byte{1}, p[:11]...)) {
			t.Fatalf("native ack %v %v %v", handled, e, out)
		}
		if _, handled, e = handleUnlimitedStatPotion567(s, role, c, p, true, &state, seq); !handled || e == nil {
			t.Fatal("duplicate acknowledged")
		}
		if _, handled, e = handleUnlimitedStatPotion567(s, role, c, p, true, &state, seq+100); !handled || e != nil {
			t.Fatalf("native scene auto re-use: %v %v", handled, e)
		}
		items, e := s.Items(ctx, role)
		if e != nil {
			t.Fatal(e)
		}
		found := false
		for _, it := range items {
			if it.Template == tc.id && it.Slot == slot && it.Quantity == 1 {
				found = true
			}
		}
		if !found {
			t.Fatal("unlimited stack lost")
		}
	}
	if _, ok, e := c.UnlimitedStatPotion567(490700411); ok || e != nil {
		t.Fatal("other action intercepted")
	}
	_ = characters.Item{}
}
