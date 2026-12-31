package characters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestInventoryExpansionStagesPersistAndDoNotConsumeWrongTicket(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "bag.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenInventoryUpgrade(ctx); e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(ctx, "Bag", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,66,2660296,2),(?,67,2660297,1),(?,68,2683675,1)`, r.ID, r.ID, r.ID); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.UpgradeInventory(ctx, r.ID, 67); e == nil {
		t.Fatal("out of order accepted")
	}
	item, n, e := s.UpgradeInventory(ctx, r.ID, 66)
	if e != nil || n != 1 || item.Quantity != 1 {
		t.Fatalf("%+v %d %v", item, n, e)
	}
	if _, _, e = s.UpgradeInventory(ctx, r.ID, 66); e == nil {
		t.Fatal("duplicate stage consumed")
	}
	for i, slot := range []uint16{67, 68} {
		item, n, e = s.UpgradeInventory(ctx, r.ID, slot)
		if e != nil || n != uint16(i+2) || item.Quantity != 0 {
			t.Fatalf("%+v %d %v", item, n, e)
		}
	}
	s.Close()
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	n, e = s.InventoryExpansion(ctx, r.ID)
	if e != nil || n != 3 {
		t.Fatalf("reopen %d %v", n, e)
	}
	if _, _, e = s.UpgradeInventory(ctx, r.ID, 66); e == nil {
		t.Fatal("max level consumed")
	}
	var q int
	s.db.QueryRow(`SELECT quantity FROM stackable_items WHERE character_id=? AND slot=66`, r.ID).Scan(&q)
	if q != 1 {
		t.Fatalf("refused ticket lost %d", q)
	}
}

func TestInventoryExpansionPurchaseAndPlacement(t *testing.T) {
	ctx := t.Context()
	s, id := discardStore(t)
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cera(ctx, id, 4000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`WITH RECURSIVE fill(n) AS (SELECT 0 UNION ALL SELECT n+1 FROM fill WHERE n<31)
		INSERT INTO stackable_items SELECT ?,65+n,500+n,1 FROM fill`, id); err != nil {
		t.Fatal(err)
	}
	purchase := func(template, count, price uint32) (uint32, error) {
		after, _, err := s.PurchaseShopProduct(ctx, id, price, 0, "inventory-test", ItemPlacement{
			Template: template, Stackable: true, SlotMin: 65, SlotMax: 120,
		}, count)
		return after, err
	}
	if _, err := s.GrantBagItem(ctx, id, "full", 999, 1, 1, "[etc]"); err == nil {
		t.Fatal("delivered in locked slot")
	}
	if _, err := purchase(2660297, 1, 990); !errors.Is(err, ErrInventoryExpansion) {
		t.Fatal("out of order", err)
	}
	if _, err := purchase(2660296, 2, 1000); !errors.Is(err, ErrInventoryExpansion) {
		t.Fatal("multi-buy", err)
	}
	if _, err := purchase(2660296, 1, 4001); err == nil {
		t.Fatal("unfunded purchase")
	}
	if level, err := s.InventoryExpansion(ctx, id); err != nil || level != 0 {
		t.Fatal(level, err)
	}
	remaining := uint32(4000)
	for stage, price := range []uint32{500, 990, 1590} {
		remaining -= price
		got, err := purchase(inventoryUpgradeTickets55[stage], 1, price)
		if err != nil || got != remaining {
			t.Fatal(stage, got, err)
		}
		if len(stackSlots(t, s, id)) != 32+stage*8 {
			t.Fatal("direct expansion deposited an extra ticket")
		}
		if level, err := s.InventoryExpansion(ctx, id); err != nil || level != uint16(stage+1) {
			t.Fatal(stage, level, err)
		}
		for i := 0; i < 8; i++ {
			want := 97 + stage*8 + i
			it, err := s.GrantBagItem(ctx, id, fmt.Sprint(want), uint32(8000+want), 1, 1, "[etc]")
			if err != nil || it.Slot != uint16(want) {
				t.Fatal(want, it, err)
			}
		}
		if _, err := s.CollectStackable(ctx, id, "full", 999, 1); err == nil {
			t.Fatal("pickup in locked slot")
		}
	}
	if _, err := purchase(2660296, 1, 500); !errors.Is(err, ErrInventoryExpansion) {
		t.Fatal("max tier", err)
	}
	if got, err := s.StoredCera(ctx, id); err != nil || got != remaining {
		t.Fatal("refused purchase changed balance", got, err)
	}
}

func TestInventoryExpansionKeepsOldSlotsVisibleWithoutEditingSave(t *testing.T) {
	s, id := discardStore(t)
	for _, slot := range []int{41, 105, 176, 209, 288} {
		if _, err := s.db.Exec("INSERT INTO stackable_items VALUES(?,?,888,1)", id, slot); err != nil {
			t.Fatal(err)
		}
		want := uint16(((slot-9)%56-32)/8 + 1)
		if level, err := s.InventoryExpansion(t.Context(), id); err != nil || level != want {
			t.Fatal(slot, want, level, err)
		}
		if _, err := s.db.Exec("DELETE FROM stackable_items WHERE character_id=?", id); err != nil {
			t.Fatal(err)
		}
	}
	if level, err := s.InventoryExpansion(t.Context(), id); err != nil || level != 0 {
		t.Fatal("display compatibility changed persisted level", level, err)
	}
}

func TestInventoryExpansionPreventsMovingIntoLockedRows(t *testing.T) {
	s, id := discardStore(t)
	ctx := t.Context()
	if _, err := s.db.Exec("INSERT INTO stackable_items VALUES(?,65,2660298,1),(?,121,777,1)", id, id); err != nil {
		t.Fatal(err)
	}
	gear, err := s.Collect(ctx, id, "gear", 888, 100)
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[material]", Stackable: true, StackLimit: 99}, id == 777
	}
	p := identitySortPermutation()
	p[121], p[153] = 153, 121
	if _, err := s.SortStackableByPermutation(ctx, id, p); err == nil {
		t.Fatal("sort unlocked a row")
	}
	move := func() error {
		_, err := s.MoveBagSlotsWith(ctx, id, 121, 153, 777, 0, 1, lookup)
		return err
	}
	equip := func() error {
		_, err := s.SwapEquipmentSlots(ctx, id, 0, gear.Slot, 0, 41, gear.Template, 0)
		return err
	}
	if move() == nil || equip() == nil {
		t.Fatal("locked move succeeded")
	}
	if _, level, err := s.UpgradeInventory(ctx, id, 65); err != nil || level != 1 {
		t.Fatal(level, err)
	}
	if err := move(); err != nil {
		t.Fatal(err)
	}
	if err := equip(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SortStackableByPermutation(ctx, id, p); err != nil {
		t.Fatal(err)
	}
}

func TestInventoryTicketPVFAndBranchConditions(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE for CN115 ticket integration")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, template := range []uint32{8251, 2660296, 2660297, 2683675, 2660298, 10005280, 10008054, 490038781, 490713820, 10333025} {
		if !IsInventoryTicket(template, tickets) {
			t.Fatalf("missing ticket %d", template)
		}
	}
	if IsInventoryTicket(1, tickets) || IsInventoryTicket(490720175, tickets) {
		t.Fatal("foreign item classified as a ticket")
	}
	ctx := t.Context()
	s, id := discardStore(t)
	r := Role{ID: id, Level: 115, Growth: 1}
	if _, err = s.db.Exec("INSERT INTO stackable_items VALUES(?,65,490038781,1),(?,66,490713820,3)", id, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.UseInventoryTicket(ctx, r, 65, 0, tickets, "[archer]"); err == nil {
		t.Fatal("wrong branch")
	}
	if _, _, err = s.UseInventoryTicket(ctx, r, 65, 490713820, tickets, "[archer]"); err == nil {
		t.Fatal("stale template")
	}
	r.Growth = 5
	if it, level, err := s.UseInventoryTicket(ctx, r, 65, 490038781, tickets, "[archer]"); err != nil || it.Quantity != 0 || level != 1 {
		t.Fatal(it, level, err)
	}
	for want := uint16(2); want <= 3; want++ {
		if it, level, err := s.UseInventoryTicket(ctx, r, 66, 0, tickets, "[archer]"); err != nil || level != want || it.Quantity != 4-uint32(want) {
			t.Fatal(it, level, err)
		}
	}
	if _, _, err = s.UseInventoryTicket(ctx, r, 66, 0, tickets, "[archer]"); !errors.Is(err, ErrInventoryExpansion) {
		t.Fatal(err)
	}
	if got := stackSlots(t, s, id)[66]; got != [2]uint32{490713820, 1} {
		t.Fatal(got)
	}
}
