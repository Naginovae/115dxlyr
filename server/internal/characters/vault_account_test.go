package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"path/filepath"
	"testing"
)

func testVaultRules() catalog.AccountVaultRules {
	return catalog.AccountVaultRules{Minimum: 60, Tiers: []catalog.AccountVaultTier{
		{Slots: 1, GoldLimit: 10000000, Cost: 100000},
		{Slots: 8, GoldLimit: 100000000, Cost: 2000000},
		{Slots: 16, GoldLimit: 150000000, Commodity: 100534, Template: 2681921},
		{Slots: 24, GoldLimit: 200000000, Material: 3037, Count: 4000},
	}}
}

func vaultCNFixture(t *testing.T) (*Store, Role, Role, Role, string) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "vault.sqlite")
	s, e := Open(path, Policy{InitialVaultSlots: 8})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.EnsureCeraWallet(ctx); e != nil {
		t.Fatal(e)
	}
	a, e := s.Create(ctx, "First", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Create(ctx, "Second", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	c, e := s.Create(ctx, "Third", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET account='other' WHERE id=?", c.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO wallets(character_id,gold) VALUES(?,3000000),(?,1),(?,200000)", a.ID, b.ID, c.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Cera(ctx, a.ID, 3000); e != nil {
		t.Fatal(e)
	}
	s.ConfigureVaultCN(testVaultRules(), nil)
	return s, a, b, c, path
}

func TestVaultAccountCostsAndLimits(t *testing.T) {
	ctx := context.Background()
	s, a, b, c, _ := vaultCNFixture(t)
	exec := func(q string, args ...any) {
		if _, e := s.db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	do := func(r Role, cmd uint16, n uint32, ok bool) {
		t.Helper()
		if e := s.AccountVaultCommand(ctx, r.ID, cmd, n); (e == nil) != ok {
			t.Fatalf("command %d amount %d error %v", cmd, n, e)
		}
	}
	verify := func(r Role, slots uint16, stored, bag uint32) {
		t.Helper()
		v, e := s.VaultPage(ctx, r.ID, AccountVaultSpace)
		if e != nil || v.Capacity != slots || v.Gold != stored {
			t.Fatalf("account page %+v %v", v, e)
		}
		if g, e := s.Gold(ctx, r.ID); e != nil || g != bag {
			t.Fatalf("wallet %d %v", g, e)
		}
	}
	do(a, 305, 0, false)
	verify(a, 0, 0, 3000000)
	exec("UPDATE characters SET level=115")
	do(b, 305, 0, false)
	do(a, 305, 0, true)
	do(a, 305, 0, false)
	do(b, 305, 0, false)
	verify(a, 1, 0, 2900000)
	do(a, 307, 3000000, false)
	do(a, 307, 300000, true)
	verify(b, 1, 300000, 1)
	verify(c, 0, 0, 200000)
	do(c, 308, 1, false)
	do(b, 308, 300001, false)
	do(b, 308, 200000, true)
	verify(b, 1, 100000, 200001)
	exec("UPDATE wallets SET gold=20000000 WHERE character_id=?", a.ID)
	do(a, 307, 10000000, false)
	verify(a, 1, 100000, 20000000)
	do(a, 306, 0, true)
	verify(a, 8, 100000, 18000000)
	do(a, 306, 0, false)
	shop := func(ok bool, bonuses ...ShopBonus) {
		t.Helper()
		_, grant, e := s.PurchaseShopProduct(ctx, a.ID, 2000, 0, "shop", ItemPlacement{Stackable: true, VaultCommodity: 100534, Template: 2681921}, 1, bonuses...)
		if (e == nil) != ok || ok && grant.Space != AccountVaultSpace {
			t.Fatalf("account shop grant %+v %v", grant, e)
		}
	}
	shop(false, ShopBonus{})
	verify(a, 8, 100000, 18000000)
	if cr, e := s.Cera(ctx, a.ID, 0); cr != 3000 || e != nil {
		t.Fatal(cr, e)
	}
	shop(true)
	verify(a, 16, 100000, 18000000)
	if cr, e := s.Cera(ctx, b.ID, 0); cr != 1000 || e != nil {
		t.Fatal(cr, e)
	}
	exec("INSERT INTO stackable_items VALUES(?,121,3037,3999)", a.ID)
	do(a, 306, 0, false)
	exec("INSERT INTO stackable_items VALUES(?,122,3037,2)", a.ID)
	do(a, 306, 0, true)
	do(a, 306, 0, false)
	verify(b, 24, 100000, 200001)
	items, e := s.Items(ctx, a.ID)
	if e != nil || len(items) != 1 || items[0].Quantity != 1 || items[0].Template != 3037 {
		t.Fatalf("materials %+v %v", items, e)
	}
}

func TestVaultCNPersonalShopAndTicket(t *testing.T) {
	ctx := context.Background()
	s, a, b, _, _ := vaultCNFixture(t)
	existing, e := s.Collect(ctx, a.ID, "existing", 9001, 3)
	if e != nil {
		t.Fatal(e)
	}
	s.vaultRules = nil
	_, e = s.MoveVaultSlot(ctx, a.ID, VaultEndpoint{Slot: existing.Slot, Template: 9001}, VaultEndpoint{Space: 2}, 1, vaultFixtureLookup())
	if e != nil {
		t.Fatal(e)
	}
	s.ConfigureVaultCN(testVaultRules(), nil)
	p, e := s.VaultPage(ctx, a.ID, 2)
	if e != nil || p.Capacity != 24 || len(p.Items) != 1 || p.Items[0].ID != existing.ID {
		t.Fatal(p, e)
	}
	buy := func(template, commodity, count uint32, ok bool) {
		t.Helper()
		_, _, err := s.PurchaseShopProduct(ctx, a.ID, 120, 0, "shop", ItemPlacement{Stackable: true, Template: template, VaultCommodity: commodity}, count)
		if (err == nil) != ok {
			t.Fatalf("purchase %d %v", template, err)
		}
	}
	buy(10333160, 106378, 1, false)
	buy(58, 100065, 1, false)
	buy(57, 100064, 2, false)
	buy(57, 100064, 1, true)
	buy(57, 100064, 1, false)
	if n, _, e := s.Vault(ctx, a.ID); n != 40 || e != nil {
		t.Fatal(n, e)
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,66,10304727,1),(?,67,10333174,1)", a.ID, a.ID); e != nil {
		t.Fatal(e)
	}
	if _, _, _, e = s.UseVaultTicket(ctx, a.ID, 66, 10333174, false); e == nil {
		t.Fatal("wrong template")
	}
	if _, _, _, e = s.UseVaultTicket(ctx, a.ID, 67, 0, false); e == nil {
		t.Fatal("second vault before first")
	}
	if _, _, n, e := s.UseVaultTicket(ctx, a.ID, 66, 0, false); e != nil || n != 264 {
		t.Fatal(n, e)
	}
	buy(10333160, 106378, 1, true)
	if _, space, n, e := s.UseVaultTicket(ctx, a.ID, 67, 0, false); e != nil || n != 264 || space != 49 {
		t.Fatal(n, space, e)
	}
	if cr, e := s.Cera(ctx, a.ID, 0); cr != 2760 || e != nil {
		t.Fatal(cr, e)
	}
	if page, e := s.VaultPage(ctx, b.ID, 49); page.Capacity != 24 || e != nil {
		t.Fatal(page, e)
	}
}

func TestVaultAccountItemIsolationAndReload(t *testing.T) {
	ctx := context.Background()
	s, a, b, c, path := vaultCNFixture(t)
	if _, e := s.db.Exec("UPDATE characters SET level=115"); e != nil {
		t.Fatal(e)
	}
	for _, r := range []Role{a, c} {
		if e := s.AccountVaultCommand(ctx, r.ID, 305, 0); e != nil {
			t.Fatal(e)
		}
	}
	if e := s.AccountVaultCommand(ctx, a.ID, 306, 0); e != nil {
		t.Fatal(e)
	}
	weapon, e := s.Collect(ctx, a.ID, "link", 9001, 3)
	if e != nil {
		t.Fatal(e)
	}
	state := make([]byte, 212)
	state[50] = 31
	if _, e = s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,'time')", weapon.ID, a.ID, state); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,65,9002,3)", a.ID); e != nil {
		t.Fatal(e)
	}
	share := false
	lookup := func(id uint32) (catalog.Item, bool) {
		v, ok := vaultFixtureLookup()(id)
		attach := "[trade]"
		if share {
			attach = "[account]"
		}
		v.Source.Cells = []pvf.Token{{Type: 3, Text: "[attach type]"}, {Type: 6, Text: attach}}
		return v, ok
	}
	move := func(r Role, src, dst VaultEndpoint, n uint32, ok bool) {
		t.Helper()
		if _, e := s.MoveVaultSlot(ctx, r.ID, src, dst, n, lookup); (e == nil) != ok {
			t.Fatalf("move %+v -> %+v %v", src, dst, e)
		}
	}
	move(a, VaultEndpoint{0, weapon.Slot, 9001}, VaultEndpoint{12, 0, 0}, 1, false)
	share = true
	move(a, VaultEndpoint{0, weapon.Slot, 9001}, VaultEndpoint{12, 0, 0}, 1, true)
	move(c, VaultEndpoint{12, 0, 9001}, VaultEndpoint{0, 9, 0}, 1, false)
	move(a, VaultEndpoint{0, 65, 9002}, VaultEndpoint{49, 0, 0}, 3, true)
	move(a, VaultEndpoint{49, 0, 9002}, VaultEndpoint{12, 1, 0}, 2, true)
	if e = s.SortVault(ctx, b.ID, 12, []uint16{1, 1}); e == nil {
		t.Fatal("duplicate sort")
	}
	if e = s.SortVault(ctx, b.ID, 12, []uint16{1, 0}); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(path, Policy{InitialVaultSlots: 8})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.ConfigureVaultCN(testVaultRules(), nil)
	p, e := s.VaultPage(ctx, b.ID, 12)
	if e != nil || len(p.Items) != 2 || p.Items[0].Quantity != 2 || p.Items[1].ID != weapon.ID || p.Items[1].State[50] != 31 {
		t.Fatal(p, e)
	}
	p, e = s.VaultPage(ctx, c.ID, 12)
	if e != nil || len(p.Items) != 0 || p.Capacity != 1 {
		t.Fatal(p, e)
	}
	move(b, VaultEndpoint{0, 9, 0}, VaultEndpoint{12, 1, 9001}, 1, true)
	move(b, VaultEndpoint{12, 0, 9002}, VaultEndpoint{0, 65, 0}, 2, true)
	items, e := s.Items(ctx, b.ID)
	if e != nil || len(items) != 2 || items[0].ID != weapon.ID || items[0].State[50] != 31 || items[1].Quantity != 2 {
		t.Fatal(items, e)
	}
	p, e = s.VaultPage(ctx, a.ID, 49)
	if e != nil || len(p.Items) != 1 || p.Items[0].Quantity != 1 {
		t.Fatal(p, e)
	}
}
