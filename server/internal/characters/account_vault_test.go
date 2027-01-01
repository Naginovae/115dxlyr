package characters

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"testing"
)

func TestAccountVaultTransactions(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if e := s.OpenQuestsAndWallets(ctx); e != nil {
		t.Fatal(e)
	}
	r2, e := s.Create(ctx, "Shared", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	r3, e := s.Create(ctx, "Separate", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET account='other-account' WHERE id=?", r3.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO wallets(character_id,gold) VALUES(?,10000000) ON CONFLICT(character_id) DO UPDATE SET gold=excluded.gold", r.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT OR IGNORE INTO wallets(character_id,gold) VALUES(?,0)", r2.ID); e != nil {
		t.Fatal(e)
	}
	rules := &catalog.AccountVaultRules{RequiredLevel: 1, Tiers: []catalog.AccountVaultTier{{Capacity: 8, GoldLimit: 10000000, Cost: 100}, {Capacity: 16, GoldLimit: 20000000, Cost: 200}}}
	lookup := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[material]", Stackable: true, StackLimit: 1000, Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[attach type]"}, {Type: 6, Text: "[account]"}}}}, id == 9001
	}
	if e = s.UpgradeAccountVault(ctx, r.ID, rules, lookup, "create", []byte{1}, true); e != nil {
		t.Fatal(e)
	}
	if e = s.UpgradeAccountVault(ctx, r.ID, rules, lookup, "create", []byte{1}, true); e != nil {
		t.Fatal(e)
	}
	if e = s.AccountVaultGold(ctx, r.ID, rules, lookup, "deposit", []byte{2}, 1000, true); e != nil {
		t.Fatal(e)
	}
	if e = s.AccountVaultGold(ctx, r.ID, rules, lookup, "deposit", []byte{2}, 1000, true); e != nil {
		t.Fatal(e)
	}
	shared, e := s.AccountVault(ctx, r2.ID, rules, lookup)
	if e != nil || shared.Gold != 1000 || shared.Capacity != 8 {
		t.Fatal(shared, e)
	}
	other, e := s.AccountVault(ctx, r3.ID, rules, lookup)
	if e != nil || other.Gold != 0 || other.Capacity != 0 {
		t.Fatal(other, e)
	}
	if e = s.AccountVaultGold(ctx, r2.ID, rules, lookup, "wrong", []byte{3}, 2000, false); e == nil {
		t.Fatal("insufficient gold accepted")
	}
	if e = s.AccountVaultGold(ctx, r2.ID, rules, lookup, "withdraw", []byte{4}, 1000, false); e != nil {
		t.Fatal(e)
	}
	if e = s.UpgradeAccountVault(ctx, r.ID, rules, lookup, "upgrade", []byte{5}, false); e != nil {
		t.Fatal(e)
	}
	lo, _, ok := StackableSlotRange("[material]")
	if !ok {
		t.Fatal("test material range missing")
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,9001,12)", r.ID, lo); e != nil {
		t.Fatal(e)
	}
	m := BagMove{FromSpace: 0, FromSlot: lo, FromID: 9001, ToSpace: 12, ToSlot: 0, Amount: 12}
	if _, e = s.MoveAccountVault(ctx, r.ID, rules, lookup, "put", []byte{6}, m); e != nil {
		t.Fatal(e)
	}
	if _, e = s.MoveAccountVault(ctx, r.ID, rules, lookup, "put", []byte{6}, m); e != nil {
		t.Fatal(e)
	}
	shared, e = s.AccountVault(ctx, r2.ID, rules, lookup)
	if e != nil || len(shared.Items) != 1 || shared.Items[0].Quantity != 12 {
		t.Fatal(shared, e)
	}
	if e = s.SortAccountVault(ctx, r2.ID, rules, lookup, "sort", []byte{7}, []uint16{1, 0}); e != nil {
		t.Fatal(e)
	}
	m = BagMove{FromSpace: 12, FromSlot: 1, FromID: 9001, ToSpace: 0, ToSlot: lo, Amount: 5}
	if _, e = s.MoveAccountVault(ctx, r2.ID, rules, lookup, "take", []byte{8}, m); e != nil {
		t.Fatal(e)
	}
	shared, e = s.AccountVault(ctx, r.ID, rules, lookup)
	if e != nil || len(shared.Items) != 1 || shared.Items[0].Quantity != 7 {
		t.Fatal(shared, e)
	}
	items, e := s.Items(ctx, r2.ID)
	if e != nil || len(items) != 1 || items[0].Quantity != 5 || len(items[0].State) != 212 {
		t.Fatal(items, e)
	}
}
func TestAccountVaultRealLegacyRows(t *testing.T) {
	path, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_ACCOUNT_VAULT_DB")
	if path == "" || db == "" {
		t.Skip("isolated fixture and actual catalog required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportAccountVault(a)
	if e != nil {
		t.Fatal(e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		if x, ok := tickets.StackableDef(id); ok {
			return x, true
		}
		return eq.Item(id)
	}
	s, e := Open(db)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	var role, role2 int64
	if e = s.db.QueryRow("SELECT min(id),max(id) FROM characters").Scan(&role, &role2); e != nil {
		t.Fatal(e)
	}
	v, e := s.AccountVault(ctx, role, rules, lookup)
	if e != nil {
		t.Fatal(e)
	}
	other, e := s.AccountVault(ctx, role2, rules, lookup)
	if e != nil || len(v.Items) != len(other.Items) {
		t.Fatal(e)
	}
	for k, i := range v.Items {
		var raw []byte
		var qty uint32
		if e = s.db.QueryRow("SELECT state FROM legacy_account_storage_item WHERE slot=? AND item_id=?", i.Slot, i.Template).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		qty = binary.LittleEndian.Uint32(raw[6:])
		if !bytes.Equal(i.State, raw) || i.Quantity != qty || !bytes.Equal(other.Items[k].State, raw) {
			t.Fatal("legacy raw mismatch", i)
		}
	}
	if len(v.Items) == 0 {
		t.Fatal("empty fixture")
	}
	t.Logf("%d shared old items match exactly across two roles; old capacity=%d active tier=%d", len(v.Items), v.LegacyCapacity, v.Capacity)
}

func TestAccountVaultGearInstanceTransfer(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if e := s.OpenQuestsAndWallets(ctx); e != nil {
		t.Fatal(e)
	}
	r2, e := s.Create(ctx, "GearRecipient", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO wallets(character_id,gold) VALUES(?,1000000) ON CONFLICT(character_id) DO UPDATE SET gold=excluded.gold", r.ID); e != nil {
		t.Fatal(e)
	}
	rules := &catalog.AccountVaultRules{RequiredLevel: 1, Tiers: []catalog.AccountVaultTier{{Capacity: 8, GoldLimit: 10000000, Cost: 100}}}
	lookup := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[weapon]", Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[attach type]"}, {Type: 6, Text: "[account]"}}}}, id == 9001
	}
	if e = s.UpgradeAccountVault(ctx, r.ID, rules, lookup, "gear-init", []byte{1}, true); e != nil {
		t.Fatal(e)
	}
	i, e := s.Collect(ctx, r.ID, "account-gear-fixture", 9001, 17)
	if e != nil {
		t.Fatal(e)
	}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], i.Template)
	binary.LittleEndian.PutUint16(raw[11:], i.Durability)
	raw[65] = 7
	raw[82] = 11
	if _, e = s.db.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,'fixture')", i.ID, r.ID, raw); e != nil {
		t.Fatal(e)
	}
	put := BagMove{FromSpace: 0, FromSlot: i.Slot, FromID: i.Template, ToSpace: 12, ToSlot: 7}
	if _, e = s.MoveAccountVault(ctx, r.ID, rules, lookup, "gear-deposit", []byte{2}, put); e != nil {
		t.Fatal(e)
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil || len(items) != 0 {
		t.Fatal(items, e)
	}
	v, e := s.AccountVault(ctx, r2.ID, rules, lookup)
	if e != nil || len(v.Items) != 1 || v.Items[0].ID != i.ID || !bytes.Equal(v.Items[0].State[2:], raw[2:]) {
		t.Fatal(v, e)
	}
	take := BagMove{FromSpace: 12, FromSlot: 7, FromID: i.Template, ToSpace: 0, ToSlot: 9}
	if _, e = s.MoveAccountVault(ctx, r2.ID, rules, lookup, "gear-withdraw", []byte{3}, take); e != nil {
		t.Fatal(e)
	}
	items, e = s.Items(ctx, r2.ID)
	if e != nil || len(items) != 1 || items[0].ID != i.ID || !bytes.Equal(items[0].State, raw) {
		t.Fatal(items, e)
	}
}
