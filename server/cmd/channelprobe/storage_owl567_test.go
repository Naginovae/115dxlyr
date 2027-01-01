package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageOwl567RealPVF(t *testing.T) {
	root := os.Getenv("DNF_TEST_CATALOG_DIR")
	if root == "" {
		t.Skip("real PVF required")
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
	s, e := characters.Open(filepath.Join(t.TempDir(), "owl.sqlite"), characters.Policy{InitialVaultSlots: 24, InitialFatigue: 156})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenQuests(t.Context()); e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(t.Context(), "Owl", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	role := r.ID
	ctx := t.Context()
	now := time.Unix(1798710000, 0)
	var p [][]byte
	for _, id := range []uint32{51, 2660234} {
		r, ok, e := c.StorageOwl567(id)
		if !ok || e != nil || r.Group != 70 || r.CooldownMS != 3000 {
			t.Fatalf("owl %d: %+v %v", id, r, e)
		}
		it, e := s.GrantBagItem(ctx, role, "native-owl-"+string(rune(id)), id, 1, 1, "[unlimited waste]")
		if e != nil {
			t.Fatal(e)
		}
		b := shopMedicine44(it.Slot, id)
		binary.LittleEndian.PutUint32(b[3:], 0x1234)
		p = append(p, b)
	}
	if _, handled, e := handleStorageOwl567(s, role, c, p[0], false, false, now); !handled || e == nil {
		t.Fatal("dungeon storage owl allowed")
	}
	if _, handled, e := handleStorageOwl567(s, role, c, shopMedicine44(8, 51), true, false, now); !handled || e == nil {
		t.Fatal("unowned owl accepted")
	}
	packets, handled, e := handleStorageOwl567(s, role, c, p[0], true, false, now)
	if e != nil || !handled || len(packets) != 5 || packets[0].ID != 44 || len(packets[0].Body) != 32 || !bytes.Equal(packets[0].Body[:12], append([]byte{1}, p[0][:11]...)) {
		t.Fatalf("owl result %v %v %v", handled, e, packets)
	}
	for i, space := range []byte{2, 49, 12} {
		if packets[2+i].ID != 13 || packets[2+i].Body[0] != space {
			t.Fatalf("missing actual page %d", space)
		}
	}
	if _, handled, e = handleStorageOwl567(s, role, c, p[1], true, false, now.Add(2999*time.Millisecond)); !handled || !errors.Is(e, characters.ErrMedicineCooldown) {
		t.Fatalf("shared cooldown %v %v", handled, e)
	}
	if packets, handled, e = handleStorageOwl567(s, role, c, p[1], true, false, now.Add(3*time.Second)); !handled || e != nil || len(packets) != 5 {
		t.Fatalf("owl after cooldown %v %v", handled, e)
	}
	items, e := s.Items(ctx, role)
	if e != nil {
		t.Fatal(e)
	}
	found := map[uint32]uint32{}
	for _, it := range items {
		if it.Template == 51 || it.Template == 2660234 {
			found[it.Template] = it.Quantity
		}
	}
	if found[51] != 1 || found[2660234] != 1 {
		t.Fatalf("owl consumed: %v", found)
	}
}
