package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func shopMedicineStore(t *testing.T) (*characters.Store, int64) {
	t.Helper()
	ctx := t.Context()
	s, err := characters.Open(filepath.Join(t.TempDir(), "medicine.sqlite"), characters.Policy{
		InitialFatigue: 156, DailyFatigueReset: &characters.FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenUpgradePotionState(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenFatiguePotions(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := s.Create(ctx, "Medicine", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	return s, role.ID
}

func shopMedicine44(slot uint16, id uint32) []byte {
	p := make([]byte, 16)
	binary.LittleEndian.PutUint16(p, slot)
	binary.LittleEndian.PutUint32(p[7:], id)
	return p
}

func shopMedicine507(slot uint16) []byte {
	p := make([]byte, 80)
	binary.LittleEndian.PutUint16(p, slot)
	binary.LittleEndian.PutUint32(p[7:], gamewire.FatigueAction55)
	p[63] = 1
	return p
}

func TestShopMedicineCN56CatalogAndUse(t *testing.T) {
	root := os.Getenv("DNF_TEST_CATALOG_DIR")
	if root == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR for CN56 shop test")
	}
	a, err := pvf.OpenScriptCache(filepath.Join(root, "scripts-conquest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	shop, err := catalog.LoadCeraShop(filepath.Join(root, "cerashop.json"), a.Snapshot().Checksum)
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadShopMedicines(a, shop)
	if err != nil {
		t.Fatal(err)
	}
	var total, speakers, recovered, fatigue int
	for _, p := range shop.Products {
		if p.Section != "[recoveryitem]" && p.Kind != "[expert town potion]" {
			continue
		}
		total++
		if err := m.checkPurchase(p.ItemID); err != nil {
			t.Fatalf("item %d: %v", p.ItemID, err)
		}
		switch {
		case p.ItemID == characters.ServerMegaphone && !m.handles(p.ItemID):
			speakers++
		case m.fatigue.Items[p.ItemID].Template == p.ItemID:
			fatigue++
		case m.client[p.ItemID].Template == p.ItemID:
			recovered++
		default:
			t.Fatalf("missing use action %d: %+v", p.ItemID, m.client[p.ItemID])
		}
	}
	t.Logf("CN56 store: %d products, %d recovery/buff, %d fatigue, %d chat", total, recovered, fatigue, speakers)
	if total != 24 || recovered != 16 || fatigue != 4 || speakers != 4 {
		t.Fatal("check CN products")
	}

	ctx := t.Context()
	s, role := shopMedicineStore(t)
	for _, id := range []uint32{2660671, 490703929, 490703930, 490703931, 490709218} {
		item, err := s.GrantBagItem(ctx, role, fmt.Sprint(id), id, 2, 100, "[waste]")
		if err != nil {
			t.Fatal(err)
		}
		p := shopMedicine44(item.Slot, id)
		out, _, _, err := m.use44(s, role, p, true, nil, 0, time.Now())
		if m.client[id].Template == 0 {
			if !errors.Is(err, catalog.ErrUnsupportedMedicine) {
				t.Fatalf("%d: %v", id, err)
			}
		} else {
			if err != nil || len(out) != 2 || out[0].ID != 44 || len(out[0].Body) != 32 || !bytes.Equal(out[0].Body[:12], append([]byte{1}, p[:11]...)) || out[1].ID != 14 {
				t.Fatalf("%d: %v, %v", id, out, err)
			}
			if _, _, _, err := m.use44(s, role, p, false, nil, 0, time.Now()); !errors.Is(err, characters.ErrMedicineCooldown) {
				t.Fatalf("reused %d: %v", id, err)
			}
		}
		items, err := s.Items(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := findSlotItem(items, 0, item.Slot)
		want := uint32(1)
		if m.client[id].Template == 0 {
			want = 2
		}
		if !ok || got.Quantity != want {
			t.Fatalf("%d: %+v, expected %d", id, got, want)
		}
	}

	if _, _, _, err = s.SpendFatigue(ctx, role, "room", 90); err != nil {
		t.Fatal(err)
	}
	spent := uint16(90)
	for _, id := range []uint32{490714043, 490706432, 490706433, 490709073} {
		item, err := s.GrantBagItem(ctx, role, fmt.Sprint(id), id, 1, 1, "[expert town potion]")
		if err != nil {
			t.Fatal(err)
		}
		p := shopMedicine507(item.Slot)
		out, used, limit, err := m.use507(s, role, p, catalog.FatiguePotions{}, id != 490706433)
		amount := map[uint32]uint16{490714043: 1, 490706432: 10, 490706433: 30, 490709073: 50}[id]
		spent -= min(amount, spent)
		if err != nil || used != spent || limit != 156 || len(out) != 3 || len(out[0].Body) != 16 || out[0].Body[8] != 1 || out[1].ID != 14 || !bytes.Equal(out[2].Body, gamewire.FatigueState(spent, 156)) {
			t.Fatalf("%d: %d/%d %v %v", id, used, limit, out, err)
		}
		if id == 490714043 {
			next, err := s.GrantBagItem(ctx, role, "again", id, 1, 1, "[expert town potion]")
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, err = m.use44(s, role, shopMedicine44(next.Slot, id), false, nil, 0, time.Now()); !errors.Is(err, characters.ErrFatigueDaily) {
				t.Fatalf("daily cap bypass: %v", err)
			}
		}
	}
}

func TestShopMedicineRejectsBadCountOrTarget(t *testing.T) {
	s, role := shopMedicineStore(t)
	ctx := t.Context()
	id := uint32(901)
	item, err := s.GrantBagItem(ctx, role, "grant", id, 2, 100, "[expert town potion]")
	if err != nil {
		t.Fatal(err)
	}
	script := catalog.Script{Cells: []pvf.Token{
		{Type: 3, Text: "[stackable type]"}, {Type: 6, Text: "[expert town potion]"}, {Value: 0},
		{Type: 3, Text: "[action type]"}, {Type: 6, Text: "[add fatigue]"}, {Value: 10},
		{Type: 3, Text: "[minimum level]"}, {Value: 1},
		{Type: 3, Text: "[cool time]"}, {Value: 1000},
		{Type: 3, Text: "[use action packet]"}, {Value: 1},
		{Type: 3, Text: "[action usable place]"}, {Type: 6, Text: "[village]"}, {Type: 6, Text: "[dungeon]"},
	}}
	rule, err := catalog.ParseFatiguePotion(id, script)
	if err != nil {
		t.Fatal(err)
	}
	m := shopMedicines{fatigue: catalog.FatiguePotions{Items: map[uint32]catalog.FatiguePotion{id: rule}}}
	p := shopMedicine507(item.Slot)
	if _, _, _, err := m.use507(s, role, p, catalog.FatiguePotions{}, false); !errors.Is(err, characters.ErrFatigueFull) {
		t.Fatalf("full fatigue: %v", err)
	}
	if _, _, _, err = s.SpendFatigue(ctx, role, "room", 25); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{2, 3, 7, 11, 15, 62, 63, 64, 79} {
		bad := bytes.Clone(p)
		bad[i]++
		if _, _, _, err := m.use507(s, role, bad, catalog.FatiguePotions{}, false); err == nil {
			t.Fatalf("accepted changed byte %d", i)
		}
		if b := shopMedicineRefusal507(bad); len(b) != 16 || b[0] != 0 || b[1] != 1 {
			t.Fatalf("failure %x", b)
		}
	}
	if _, used, _, err := m.use507(s, role, p, catalog.FatiguePotions{}, true); err != nil || used != 15 {
		t.Fatalf("use: %d, %v", used, err)
	}
	if _, _, _, err := m.use44(s, role, shopMedicine44(item.Slot, id), false, nil, 0, time.Now()); !errors.Is(err, characters.ErrMedicineCooldown) {
		t.Fatalf("cooldown bypass: %v", err)
	}
	got, used, _, err := s.UseFatiguePotion(ctx, role, item.Slot, rule, false, time.Now().Add(time.Second))
	if err != nil || got.Quantity != 0 || used != 5 {
		t.Fatalf("reuse without daily cap: %+v used=%d %v", got, used, err)
	}
}
