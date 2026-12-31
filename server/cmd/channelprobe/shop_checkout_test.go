package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestCNShopPackQuotes(t *testing.T) {
	p := catalog.CeraShopProduct{CommodityID: 100035, ItemID: 1085, Count: 100, CeraPrice: 1580, Stackable: true}
	b := make([]byte, 64)
	b[2] = 1
	binary.LittleEndian.PutUint32(b[7:], p.CommodityID)
	binary.LittleEndian.PutUint32(b[11:], 2)
	request, err := characters.DecodeCeraPurchase(b)
	if err != nil {
		t.Fatal(err)
	}
	q, err := quoteShopProduct(p, request.Items[0].Quantity)
	if err != nil || q.units != 200 || q.packs != 2 || q.cera != 3160 || q.gold != 0 {
		t.Fatal(q, err)
	}
	reply := gamewire.CeraPurchaseAck(gamewire.CeraCategoryAll, p.CommodityID, q.packs, nil)
	if binary.LittleEndian.Uint32(reply[32:]) != 2 {
		t.Fatal("cart acknowledgement must count packs")
	}
	for _, qty := range []uint32{0, math.MaxUint32, math.MaxInt32/1580 + 1} {
		if _, err = quoteShopProduct(p, qty); err == nil {
			t.Fatalf("accepted invalid quantity %d", qty)
		}
	}
	p.CeraPrice = 0
	if _, err = quoteShopProduct(p, 1); err == nil {
		t.Fatal("unpriced")
	}
	p.GoldPrice = 500000
	q, err = quoteShopProduct(p, 2)
	if err != nil || q.cera != 0 || q.gold != 1000000 {
		t.Fatal(q, err)
	}
	p.StackLimit = 100
	if _, err = quoteShopProduct(p, 2); err == nil {
		t.Fatal("overstack")
	}
	p.Stackable = false
	p.GoldPrice = 7
	p.CeraPrice = 500
	q, err = quoteShopProduct(p, 1)
	if err != nil || q.gold != 0 || q.cera != 500 || q.units != 1 {
		t.Fatal("rental duration interpreted as price", q, err)
	}
}

func openCNShopTest(t *testing.T, path string, rules catalog.ShopContracts) *characters.Store {
	t.Helper()
	s, err := characters.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, init := range []func(context.Context) error{s.OpenGameplay, s.OpenQuestsAndWallets, s.OpenInventoryUpgrade} {
		if err = init(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.OpenShopContracts(t.Context(), rules); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCNShopCurrentProductsAndContracts(t *testing.T) {
	dir, path := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if dir == "" || path == "" {
		t.Skip("requires the running CN shop and script cache")
	}
	ctx := t.Context()
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	shop, err := catalog.LoadCeraShop(filepath.Join(dir, "cerashop.json"), a.Snapshot().Checksum)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := catalog.ImportShopContracts(a)
	if err != nil || rules.SkillLevels != 5 || rules.GrowthPercent != 20 || rules.EquipmentLevels[1] != 10 {
		t.Fatal("premium effects", rules, err)
	}
	for _, id := range []uint32{35, 47, 10000387, 2660408, 10000389, 490706833, 490706834, 490706835} {
		if rules.ByItem[id].Type == 0 {
			t.Fatalf("missing premium for %d", id)
		}
	}
	db := filepath.Join(t.TempDir(), "checkout.sqlite")
	s := openCNShopTest(t, db, rules)
	buyer, err := s.Create(ctx, "ShopRole", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	sibling, err := s.Create(ctx, "Sibling", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	cera, err := s.Cera(ctx, buyer.ID, 100000000)
	if err != nil {
		t.Fatal(err)
	}
	gold, err := s.CollectGold(ctx, buyer.ID, "shop-start", 100000000)
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadShopMedicines(a, shop)
	if err != nil {
		t.Fatal(err)
	}
	var total, packages, expansions, contracts, coins, speakers, medicines, keys, deliveryOnly int
	bonusTable, err := loadDanjinBonuses(a, shop)
	if err != nil || len(bonusTable) != 4 {
		t.Fatal("Danjin bonuses", bonusTable, err)
	}
	for _, commodity := range shop.SortedCommodities() {
		p := shop.Products[commodity]
		if !p.Stackable {
			continue
		}
		q, err := quoteShopProduct(p, 1)
		if err != nil {
			t.Fatalf("%d: %v", commodity, err)
		}
		lo, hi, ok := catalog.StackableSlotRange(p.Kind)
		if !ok || q.units == 0 || (q.cera == 0) == (q.gold == 0) {
			t.Fatalf("%d invalid quote %+v", commodity, q)
		}
		total++
		if err = m.checkPurchase(p.ItemID); err != nil {
			t.Fatal(commodity, err)
		}
		bonuses, err := bonusTable.quote(p, q)
		if err != nil {
			t.Fatal(commodity, err)
		}
		switch {
		case characters.IsFixedInventoryTicket(p.ItemID):
			expansions++
		case s.IsShopContract(p.ItemID):
			contracts++
		case p.ItemID == 1:
			coins++
		case p.Kind == avatarCeraPackage || p.Kind == usableCeraPackage || p.Kind == "[booster]":
			packages++
		case p.ItemID == characters.ServerMegaphone:
			speakers++
		case p.ItemID == 490711262:
			keys++
		case m.handles(p.ItemID):
			medicines++
		default:
			deliveryOnly++
		}
		placement := characters.ItemPlacement{Template: p.ItemID, Stackable: true, StackLimit: p.StackLimit, SlotMin: lo, SlotMax: hi}
		after, got, err := s.PurchaseShopProduct(ctx, buyer.ID, q.cera, q.gold, "checkout", placement, q.units, bonuses...)
		cera -= q.cera
		gold -= q.gold
		if err != nil || after != cera || got.Template != p.ItemID || got.Quantity < q.units {
			t.Fatalf("%d: delivery %+v balance %d vs %d: %v", commodity, got, after, cera, err)
		}
		if p.ItemID == 1 && got.Slot != 1 {
			t.Fatal("revive coins in normal bag")
		}
		if p.ItemID == catalog.DanjinSpeed {
			items, err := s.Items(ctx, buyer.ID)
			if err != nil || len(bonuses) != 2 {
				t.Fatal("missing bundled items", err)
			}
			for j, gift := range bonuses {
				want := uint32(490711261 + j)
				if gift.Template != want || gift.Count != q.units {
					t.Fatalf("commodity %d unexpected gift %+v", commodity, gift)
				}
				found := false
				for _, item := range items {
					if item.Template == want && item.Quantity == q.units {
						if _, err = s.ConsumeStackableCount(ctx, buyer.ID, item.Slot, want, q.units); err != nil {
							t.Fatal(err)
						}
						found = true
					}
				}
				if !found {
					t.Fatalf("commodity %d gift %d missing", commodity, want)
				}
			}
		}
		if p.ItemID == 490711262 {
			if q.units != 1 || q.gold != 1200000 || got.Quantity != 1 || got.Slot < lo || got.Slot > hi {
				t.Fatalf("gold key %d %+v", commodity, got)
			}
			book, err := s.GrantBagItem(ctx, buyer.ID, "test-book", 490711261, 1, 0, "[random upgradable legacy]")
			if err != nil {
				t.Fatal(err)
			}
			jar, replay, err := s.UseDanjinSeal(ctx, buyer.ID, "checkout-key", book.Slot, got.Slot, 1)
			if err != nil || replay || jar.Template != danjinJarItem || jar.Quantity != 1 {
				t.Fatal("key use", jar, replay, err)
			}
			if _, err = s.ConsumeStackableCount(ctx, buyer.ID, jar.Slot, jar.Template, 1); err != nil {
				t.Fatal(err)
			}
		} else if p.ItemID != 1 && !characters.IsFixedInventoryTicket(p.ItemID) && !s.IsShopContract(p.ItemID) {
			// Clear the fixture between rows. This is a placement test only.
			// The package and medicine tests execute their native actions.
			if got.Slot < lo || got.Slot > hi || got.Quantity != q.units {
				t.Fatal("delivery page", commodity, got)
			}
			if _, err = s.ConsumeStackableCount(ctx, buyer.ID, got.Slot, p.ItemID, q.units); err != nil {
				t.Fatal("fixture cleanup", commodity, err)
			}
		}
		if characters.IsFixedInventoryTicket(p.ItemID) {
			if _, _, err = s.PurchaseShopProduct(ctx, buyer.ID, q.cera, q.gold, "repeat", placement, q.units); !errors.Is(err, characters.ErrInventoryExpansion) {
				t.Fatal("repeat expansion", err)
			}
		}
	}
	if total != 353 || packages != 47 || expansions != 3 || contracts != 8 || coins != 6 || speakers != 4 || medicines != 20 || keys != 1 || deliveryOnly != 264 {
		t.Fatal(total, packages, expansions, contracts, coins, speakers, medicines, keys, deliveryOnly)
	}
	t.Logf("checked %d shop rows: %d packages, %d stages, %d contracts, %d revive coin rows, %d medicine rows, %d megaphones, %d key, %d delivery only", total, packages, expansions, contracts, coins, medicines, speakers, keys, deliveryOnly)
	s.Close()
	s = openCNShopTest(t, db, rules)
	if level, err := s.InventoryExpansion(ctx, buyer.ID); err != nil || level != 3 {
		t.Fatal(level, err)
	}
	if siblingLevel, err := s.InventoryExpansion(ctx, sibling.ID); err != nil || siblingLevel != 0 {
		t.Fatal(siblingLevel, err)
	}
	if actual, err := s.StoredCera(ctx, buyer.ID); err != nil || actual != cera {
		t.Fatal("wrong cera", cera, actual, err)
	}
	if actual, err := s.Gold(ctx, buyer.ID); err != nil || actual != gold {
		t.Fatal("wrong gold", gold, actual, err)
	}
	var types []byte
	err = sendShopContracts(s, sibling.ID, func(k byte, id uint16, b []byte) error {
		if k != 0 || id != 66 || len(b) != 16 || binary.LittleEndian.Uint16(b) != 2 {
			t.Fatalf("bad contract packet %x", b)
		}
		if remaining := binary.LittleEndian.Uint64(b[3:]); remaining < 8*86400-60 || remaining > 8*86400 {
			t.Fatal("stacked contract duration", remaining, b[2])
		}
		types = append(types, b[2])
		return nil
	})
	if err != nil || string(types) != string([]byte{22, 27, 84, 97}) || s.CombatXP(ctx, sibling.ID, 100) != 120 {
		t.Fatal("restore", types, err)
	}
}

func TestCNShopGoldAndContractRollback(t *testing.T) {
	ctx := t.Context()
	rules := catalog.ShopContracts{ByItem: map[uint32]catalog.ShopContract{31: {Type: 22, Seconds: 3 * 86400}}}
	s := openCNShopTest(t, filepath.Join(t.TempDir(), "rollback.sqlite"), rules)
	buyer, err := s.Create(ctx, "Rollback", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	id := buyer.ID
	if _, err = s.Cera(ctx, id, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CollectGold(ctx, id, "initial", 500); err != nil {
		t.Fatal(err)
	}
	p := characters.ItemPlacement{Template: 490706836, Stackable: true, SlotMin: 65, SlotMax: 65}
	if _, _, err = s.PurchaseShopProduct(ctx, id, 0, 501, "poor", p, 1); err == nil {
		t.Fatal("bought without gold")
	}
	if _, _, err = s.PurchaseShopProduct(ctx, id, 0, 300, "box", p, 1); err != nil {
		t.Fatal(err)
	}
	p.Template = 490714045
	if _, _, err = s.PurchaseShopProduct(ctx, id, 0, 100, "full", p, 1); err == nil {
		t.Fatal("delivered into occupied page")
	}
	if gold, err := s.Gold(ctx, id); err != nil || gold != 200 {
		t.Fatal("gold leaked", gold, err)
	}
	bad := characters.BoosterUse{Role: id, Slot: 65, Template: 490706836, Rewards: []characters.BoosterReward{
		{Template: 31, Stackable: true, Count: 1}, {Template: 123, Stackable: true, Count: 1},
	}}
	if _, _, err = s.UseBooster(ctx, bad); err == nil {
		t.Fatal("partial reward accepted")
	}
	if active, err := s.ShopContracts(ctx, id); err != nil || len(active) != 0 {
		t.Fatal("partial contract", active, err)
	}
	bad.Rewards = bad.Rewards[:1]
	if _, _, err = s.UseBooster(ctx, bad); err != nil {
		t.Fatal("source lost", err)
	}
	if _, _, err = s.UseBooster(ctx, bad); err == nil {
		t.Fatal("replay accepted")
	}
	if active, err := s.ShopContracts(ctx, id); err != nil || len(active) != 1 || active[0].Remaining > 3*86400 {
		t.Fatal(active, err)
	}
	old, err := s.GrantBagItem(ctx, id, "old", 31, 1, 1, "[cera]")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UseBagContract(ctx, id, old.Slot+1, 31); err == nil {
		t.Fatal("stale slot")
	}
	if used, err := s.UseBagContract(ctx, id, old.Slot, 31); err != nil || used.Quantity != 0 {
		t.Fatal("old item", used, err)
	}
	if _, err = s.UseBagContract(ctx, id, old.Slot, 31); err == nil {
		t.Fatal("old item duplicate")
	}
	if active, err := s.ShopContracts(ctx, id); err != nil || len(active) != 1 || active[0].Remaining < 6*86400-5 || active[0].Remaining > 6*86400 {
		t.Fatal("old extension", active, err)
	}
}
