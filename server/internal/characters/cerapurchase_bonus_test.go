package characters

import (
	"maps"
	"strings"
	"testing"
)

func TestPurchaseShopProductBonuses(t *testing.T) {
	ctx := t.Context()
	s, id := discardStore(t)
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cera(ctx, id, 5000); err != nil {
		t.Fatal(err)
	}
	potion := ItemPlacement{Template: 490711260, Stackable: true, SlotMin: 65, SlotMax: 120}
	var total uint32
	balance := uint32(5000)
	for _, count := range []uint32{1, 10, 50, 100, 200} {
		after, granted, err := s.PurchaseShopProduct(ctx, id, 100, 0, "test:potion", potion, count,
			ShopBonus{Template: 490711261, Count: count, Kind: "[random upgradable legacy]"},
			ShopBonus{Template: 490711262, Count: count, Kind: "[material]"})
		if err != nil {
			t.Fatal(err)
		}
		balance -= 100
		total += count
		if after != balance || granted.Template != potion.Template || granted.Slot != 65 || granted.Quantity != total {
			t.Fatalf("count %d: balance %d, granted %+v", count, after, granted)
		}
		want := map[uint16][2]uint32{65: {490711260, total}, 66: {490711261, total}, 121: {490711262, total}}
		if got := stackSlots(t, s, id); !maps.Equal(got, want) {
			t.Fatalf("count %d: stacks %v, want %v", count, got, want)
		}
	}
	if got, err := s.StoredCera(ctx, id); err != nil || got != balance {
		t.Fatal(got, err)
	}
}

func TestPurchaseShopProductBonusFullBagRollback(t *testing.T) {
	ctx := t.Context()
	s, id := discardStore(t)
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cera(ctx, id, 5000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectGold(ctx, id, "test:gold", 3000); err != nil {
		t.Fatal(err)
	}
	// Leave room for the potion and notebook. The final bonus needs a material
	// slot, so failure must undo both a merge and an insert.
	if _, err := s.db.Exec("INSERT INTO stackable_items VALUES(?,65,490711260,2)", id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`WITH RECURSIVE fill(n) AS (SELECT 0 UNION ALL SELECT n+1 FROM fill WHERE n<31)
		INSERT INTO stackable_items SELECT ?,121+n,500+n,1 FROM fill`, id); err != nil {
		t.Fatal(err)
	}
	before := stackSlots(t, s, id)
	potion := ItemPlacement{Template: 490711260, Stackable: true, SlotMin: 65, SlotMax: 120}
	for _, price := range []struct{ cera, gold uint32 }{{100, 0}, {0, 500}} {
		_, _, err := s.PurchaseShopProduct(ctx, id, price.cera, price.gold, "test:potion", potion, 10,
			ShopBonus{Template: 490711261, Count: 10, Kind: "[random upgradable legacy]"},
			ShopBonus{Template: 490711262, Count: 10, Kind: "[material]"})
		if err == nil || !strings.Contains(err.Error(), "490711262") {
			t.Fatalf("expected failure placing key, got %v", err)
		}
		if got := stackSlots(t, s, id); !maps.Equal(got, before) {
			t.Fatalf("partial purchase persisted: %v", got)
		}
		if got, err := s.StoredCera(ctx, id); err != nil || got != 5000 {
			t.Fatal(got, err)
		}
		if got, err := s.Gold(ctx, id); err != nil || got != 3000 {
			t.Fatal(got, err)
		}
	}
}
