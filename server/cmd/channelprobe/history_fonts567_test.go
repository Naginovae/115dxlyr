package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestHistoryFonts567(t *testing.T) {
	src := testSelectionSource(t)
	products, err := catalog.LoadHistoryShop567(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "history-shop-56715.json"), src.tickets)
	if err != nil {
		t.Fatal(err)
	}
	fonts, err := loadHistoryFonts567(products, src.tickets)
	if err != nil {
		t.Fatal(err)
	}
	const template, skin = 490037529, 400000064
	if len(fonts.items) != 32 || fonts.items[template].SkinID != skin || !fonts.items[template].ExcludeRaid {
		t.Fatalf("unexpected historical fonts %v", fonts.items)
	}
	for _, id := range []uint32{490041142, 490718545, 490718546, 490718551, 490718552} {
		if fonts.items[id].SkinID == 0 {
			t.Fatalf("font box reward %d not supported", id)
		}
	}
	store, roleID, slot := ceraPackageBuyer(t, template)
	role := characters.Role{ID: roleID}
	extra, err := store.GrantBagItem(t.Context(), roleID, "extra", template, 1, 0, "[waste]")
	if err != nil || extra.Slot != slot || extra.Quantity != 2 {
		t.Fatalf("prepare two copies: %+v %v", extra, err)
	}
	if p, err := fonts.snapshot(store, roleID); err != nil || len(p) != 0 {
		t.Fatalf("empty login: %v %v", p, err)
	}
	le := binary.LittleEndian
	use := make([]byte, 80)
	le.PutUint16(use, slot)
	use[63] = 1
	if _, handled, _ := fonts.handle(store, role, 507, use, true, false); handled {
		t.Fatal("unrelated C507 intercepted")
	}
	le.PutUint32(use[7:], 198)
	checkReject := func(r characters.Role, op uint16, p []byte, town, raid bool) {
		t.Helper()
		got, handled, err := fonts.handle(store, r, op, p, town, raid)
		if !handled || err == nil || len(got) != 1 || got[0].ID != op || got[0].Kind != 1 || got[0].Body[0] != 0 {
			t.Fatalf("accepted invalid C%d: %v %v", op, got, err)
		}
	}
	checkReject(role, 507, use, false, false)
	checkReject(role, 507, use, true, true)
	checkReject(role, 507, use[:79], true, false)
	for _, i := range []int{2, 3, 11, 15, 62, 63, 67, 79} {
		bad := bytes.Clone(use)
		bad[i]++
		checkReject(role, 507, bad, true, false)
	}
	sel := make([]byte, 88)
	le.PutUint32(sel, 2)
	le.PutUint32(sel[8:], skin)
	checkReject(role, 1565, sel, true, false)
	for i, action := range []uint32{198, 169} {
		le.PutUint32(use[7:], action)
		got, handled, err := fonts.handle(store, role, 507, use, true, false)
		if !handled || err != nil || len(got) != 5 || got[0].ID != 507 || got[0].Body[0] != 1 || le.Uint32(got[0].Body[4:]) != action || got[0].Body[8] != byte(1-i) || got[4].ID != 14 {
			t.Fatalf("register action %d: %v %v", action, got, err)
		}
		page := got[1].Body
		if got[1].ID != 1545 || len(page) != 40 || page[0] != 2 || le.Uint16(page[1:]) != 3 || le.Uint32(page[3:]) != catalog.NormalFont567 || le.Uint32(page[11:]) != catalog.CumulativeFont567 || le.Uint32(page[19:]) != skin || le.Uint16(page[27:]) != 0 {
			t.Fatalf("bad damage font page: %x", page)
		}
		items, err := store.Items(t.Context(), roleID)
		if err != nil || len(items) != 1 || items[0].Template != template || items[0].Quantity != 1 {
			t.Fatalf("registration inventory: %+v %v", items, err)
		}
	}
	for _, i := range []int{4, 12, 87} {
		bad := bytes.Clone(sel)
		bad[i] = 1
		checkReject(role, 1565, bad, true, false)
	}
	for _, category := range []uint32{2, 6, 6} {
		le.PutUint32(sel, category)
		got, handled, err := fonts.handle(store, role, 1565, sel, true, false)
		if !handled || err != nil || len(got) != 2 || got[0].ID != 1546 || len(got[0].Body) != 16 || got[0].Body[0] != byte(category) || le.Uint32(got[0].Body[1:]) != skin || got[1].ID != 1565 || len(got[1].Body) != 96 || got[1].Body[0] != 1 || !bytes.Equal(got[1].Body[1:89], sel) {
			t.Fatalf("select %d: %+v %v", category, got, err)
		}
	}
	other, err := store.Create(t.Context(), "Other", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	checkReject(other, 1565, sel, true, false)
	if p, err := fonts.snapshot(store, other.ID); err != nil || len(p) != 0 {
		t.Fatalf("ownership leaked: %v %v", p, err)
	}
	if p, err := fonts.snapshot(store, roleID); err != nil || len(p) != 3 || le.Uint32(p[1].Body[1:]) != skin || le.Uint32(p[2].Body[1:]) != skin {
		t.Fatalf("relogin: %v %v", p, err)
	}
	le.PutUint32(sel[8:], catalog.CumulativeFont567)
	if _, handled, err := fonts.handle(store, role, 1565, sel, true, false); !handled || err != nil {
		t.Fatalf("restore default: %v", err)
	}
	if p, err := fonts.snapshot(store, roleID); err != nil || len(p) != 3 || le.Uint32(p[1].Body[1:]) != skin || le.Uint32(p[2].Body[1:]) != catalog.CumulativeFont567 {
		t.Fatalf("default reset: %v %v", p, err)
	}
}
