package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Exercise the four checkout paths with the actual catalog, not synthetic
// effect flags: payment -> bag -> native command -> authoritative slot.
func TestCNShopBuyThenUse(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to CN cache")
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	shop, err := catalog.LoadCeraShop(filepath.Join(dir, "cerashop.json"), a.Snapshot().Checksum)
	if err != nil {
		t.Fatal(err)
	}
	med, err := loadShopMedicines(a, shop)
	if err != nil {
		t.Fatal(err)
	}
	gifts, err := loadDanjinBonuses(a, shop)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	s, id := shopMedicineStore(t)
	if err = s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.AddExperience(ctx, id, "chat", 1, func(uint64) byte { return 50 }); err != nil {
		t.Fatal(err)
	}
	balance, err := s.Cera(ctx, id, 1000000)
	if err != nil {
		t.Fatal(err)
	}
	var state medicineSession
	speaker := shopMegaphoneSession{server: 2, channel: 33}
	n := 0
	for _, commodity := range shop.SortedCommodities() {
		p := shop.Products[commodity]
		switch p.ItemID {
		case catalog.RemyAid, catalog.ManaJuice, catalog.DanjinSpeed, characters.ServerMegaphone:
		default:
			continue
		}
		n++
		now := time.Unix(1770000000+int64(n*301), 0)
		seq := uint16(n * 5)
		q, err := quoteShopProduct(p, 2)
		if err != nil || med.checkPurchase(p.ItemID) != nil {
			t.Fatalf("checkout %d: %v", commodity, err)
		}
		bonuses, err := gifts.quote(p, q)
		if err != nil {
			t.Fatal(err)
		}
		ack := shopPurchaseAck(commodity, q.packs, bonuses)
		if binary.LittleEndian.Uint32(ack[6:]) != commodity || binary.LittleEndian.Uint32(ack[len(ack)-5:]) != 2 || int(binary.LittleEndian.Uint16(ack[22:])) != len(bonuses) {
			t.Fatalf("purchase reply %x", ack)
		}
		if p.ItemID == catalog.DanjinSpeed && (len(ack) != 53 || binary.LittleEndian.Uint32(ack[24:]) != 490711261 || binary.LittleEndian.Uint32(ack[28:]) != q.units || binary.LittleEndian.Uint32(ack[32:]) != 490711262 || binary.LittleEndian.Uint32(ack[36:]) != q.units) {
			t.Fatal("bonus ACK", ack)
		}
		lo, hi, _ := catalog.StackableSlotRange(p.Kind)
		after, item, err := s.PurchaseShopProduct(ctx, id, q.cera, q.gold, "test-shop", characters.ItemPlacement{Template: p.ItemID, Stackable: true, SlotMin: lo, SlotMax: hi, StackLimit: p.StackLimit}, q.units, bonuses...)
		if err != nil || after+q.cera != balance || item.Template != p.ItemID || item.Quantity < q.units {
			t.Fatal(commodity, item, after, err)
		}
		balance = after
		req := shopMedicine44(item.Slot, item.Template)
		spent := uint32(1)
		var updates []entryPacket
		if item.Template == characters.ServerMegaphone {
			send := func(kind byte, op uint16, b []byte) error {
				updates = append(updates, entryPacket{"test", kind, op, b})
				return nil
			}
			handled, err := speaker.handle(s, characters.Role{ID: id, Name: "Medicine"}, 17, megaphoneRequest(t, 0x4e, uint16(id), "本地测试"), seq, send)
			if err != nil || !handled || len(updates) != 3 || updates[0].ID != 118 {
				t.Fatal(commodity, updates, err)
			}
		} else {
			town := item.Template == catalog.DanjinSpeed
			if town {
				if _, _, _, err = med.use44(s, id, req, true, &state, seq, now); !errors.Is(err, errTownMedicine) {
					t.Fatal("town potion inside dungeon", err)
				}
			}
			updates, _, _, err = med.use44(s, id, req, !town, &state, seq, now)
			if err != nil || len(updates) != 2 || updates[0].ID != 44 || len(updates[0].Body) != 32 {
				t.Fatal(commodity, err, updates)
			}
			effect := map[uint32]uint32{8: 1118, 1085: 1119, 490711260: 490711260}[item.Template]
			if binary.LittleEndian.Uint32(updates[0].Body[8:]) != effect || !bytes.Equal(updates[0].Body[1:8], req[:7]) {
				t.Fatalf("bad action %x", updates[0].Body)
			}
			if _, _, _, err = med.use44(s, id, req, !town, &state, seq, now); err == nil {
				t.Fatal("duplicate spent", commodity)
			}
			switch item.Template {
			case catalog.ManaJuice:
				updates, _, _, err = med.use44(s, id, req, true, &state, seq+1, now)
				if err != nil {
					t.Fatal("juice has no cooldown", err)
				}
				spent++
			case catalog.RemyAid:
				if _, _, _, err = med.use44(s, id, req, true, &state, seq+1, now.Add(9999*time.Millisecond)); !errors.Is(err, characters.ErrMedicineCooldown) {
					t.Fatal("early Remy reuse", err)
				}
			case catalog.DanjinSpeed:
				if !state.until.Equal(now.Add(5*time.Minute)) || state.speedPercent != 20 {
					t.Fatal(state)
				}
				if _, _, _, err = med.use44(s, id, req, false, &state, seq+1, now.Add(299*time.Second)); !errors.Is(err, errSpeedActive) || !state.until.Equal(now.Add(5*time.Minute)) {
					t.Fatal("speed extended", state, err)
				}
			}
		}
		item.Quantity -= spent
		final := updates[len(updates)-1]
		want := gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(item)}, false)
		if final.ID != 14 || !bytes.Equal(final.Body, want) {
			t.Fatalf("inventory reply %d", commodity)
		}
		items, err := s.Items(ctx, id)
		got, found := findSlotItem(items, 0, item.Slot)
		if err != nil || !found || got.Template != p.ItemID || got.Quantity != item.Quantity {
			t.Fatal(commodity, got, err)
		}
		for _, v := range items {
			if v.Template == 1118 || v.Template == 1119 {
				t.Fatal("effect template in inventory", v)
			}
		}
	}
	if n != 12 {
		t.Fatal(n)
	}
}

func TestShopMedicineSpeedTransitions(t *testing.T) {
	now := time.Unix(1770000000, 0)
	s := medicineSession{speedRole: 42, speedPercent: 20, until: now.Add(5 * time.Minute)}
	detail := func(speed float32) []byte {
		b, err := gamewire.UserInfoAddition565(42, map[string]float32{"[move speed]": speed, "[hp max]": 500, "[mp max]": 445})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	base, fast := detail(850), detail(1020)
	for _, step := range []struct {
		seconds               int
		town, change, boosted bool
	}{
		{0, true, true, true}, {1, true, false, true}, {2, false, true, false}, {100, true, true, true}, {299, true, false, true}, {300, true, true, false}, {301, true, false, false},
	} {
		tick := now.Add(time.Duration(step.seconds) * time.Second)
		refreshed := false
		if !s.reconcile(42, step.town, tick, func() bool {
			refreshed = true
			got := s.detail(base, 42, step.town, tick)
			want := base
			if step.boosted {
				want = fast
			}
			return bytes.Equal(got, want)
		}) || refreshed != step.change || s.published != step.boosted || !bytes.Equal(base, detail(850)) {
			t.Fatal(step, s)
		}
	}
	if !s.until.IsZero() {
		t.Fatal("timer still active")
	}
	s = medicineSession{speedRole: 42, speedPercent: 20, until: now.Add(5 * time.Minute)}
	if out := s.detail(base, 77, true, now); !bytes.Equal(base, out) {
		t.Fatal("other role received buff")
	}
	if !s.reconcile(77, true, now, nil) || s.active(42, now) {
		t.Fatal("character change retained speed")
	}
}

func TestCNShopDanjinEventAndUnsupportedEntries(t *testing.T) {
	ids := danjinOpenEvents([]uint16{2816, 4171})
	if !slices.Equal(ids, []uint16{2816, 4171, 2636}) || !slices.Equal(ids, danjinOpenEvents(ids)) {
		t.Fatal(ids)
	}
	if _, err := gamewire.ActiveEvents565(ids); err != nil {
		t.Fatal(err)
	}
	m := shopMedicines{client: map[uint32]catalog.ShopMedicine{999: {}}}
	if !errors.Is(m.checkPurchase(999), catalog.ErrUnsupportedMedicine) {
		t.Fatal("unknown action must not charge")
	}
	if _, err := (danjinBonusTable{}).quote(catalog.CeraShopProduct{ItemID: catalog.DanjinSpeed, CommodityID: 106226}, shopQuote{packs: 1, units: 1}); err == nil {
		t.Fatal("incomplete bundle")
	}
}
