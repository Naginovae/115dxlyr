package characters

import (
	"dnflocal/internal/catalog"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestShopMedicineCooldownAndSlotAtomicity(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "shop-medicine.sqlite")
	open := func() *Store {
		s, err := Open(path, Policy{InitialFatigue: 156})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.OpenGameplay(ctx); err != nil {
			t.Fatal(err)
		}
		if err := s.OpenUpgradePotionState(ctx); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	role, err := s.Create(ctx, "Recovery", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.GrantBagItem(ctx, role.ID, "medicine1", 800, 2, 100, "[waste]")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.GrantBagItem(ctx, role.ID, "medicine2", 801, 1, 100, "[waste]")
	if err != nil {
		t.Fatal(err)
	}
	rule := catalog.ShopMedicine{Template: a.Template, MinimumLevel: 1, Group: 2, CooldownMS: 10000}
	now := time.Now()
	if _, err = s.UseShopMedicine(ctx, role.ID, b.Slot, rule, now); err == nil {
		t.Fatal("wrong slot used")
	}
	first, err := s.UseShopMedicine(ctx, role.ID, a.Slot, rule, now)
	if err != nil || first.Quantity != 1 {
		t.Fatalf("failed slot check left cooldown: %+v %v", first, err)
	}
	s.Close()
	s = open()
	rule.Template = b.Template
	if _, err = s.UseShopMedicine(ctx, role.ID, b.Slot, rule, now.Add(9999*time.Millisecond)); !errors.Is(err, ErrMedicineCooldown) {
		t.Fatalf("shared cooldown lost on restart: %v", err)
	}
	second, err := s.UseShopMedicine(ctx, role.ID, b.Slot, rule, now.Add(10*time.Second))
	if err != nil || second.Quantity != 0 {
		t.Fatalf("cooldown expiry or quantity mismatch: %+v %v", second, err)
	}
	items, err := s.Items(ctx, role.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Template == b.Template || item.Template == a.Template && item.Quantity != 1 {
			t.Fatalf("incorrect final stack %+v", item)
		}
	}
}
