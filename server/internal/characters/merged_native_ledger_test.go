package characters

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"os"
	"path/filepath"
	"testing"
)

func TestMergedNativeLedgersAgainstSavedCopy(t *testing.T) {
	source := os.Getenv("DNF_TEST_COMPARE_DB")
	if source == "" {
		t.Skip("dedicated snapshot required")
	}
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	var role int64
	if e = s.db.QueryRow("SELECT id FROM characters ORDER BY id LIMIT 1").Scan(&role); e != nil {
		t.Fatal(e)
	}
	if e = s.ConfigureNativeMaterialSlotsCN(ctx); e != nil {
		t.Fatal(e)
	}
	rows, _, e := s.SharedMaterialRows(ctx, role)
	if e != nil || len(rows) != 17 {
		t.Fatal(rows, e)
	}
	balances, e := s.SharedMaterialsCN(ctx, role)
	if e != nil {
		t.Fatal(e)
	}
	for n, row := range rows {
		if balances[n] != row.Quantity {
			t.Fatal("material mismatch", n)
		}
	}
	var count, qty uint32
	if e = s.db.QueryRow("SELECT count(*),coalesce(sum(quantity),0) FROM carried_stacks_cn WHERE character_id=? AND slot=363", role).Scan(&count, &qty); e != nil || count > 1 || qty != balances[0] {
		t.Fatal(count, qty, e)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	item, active, e := creditSharedCN(ctx, tx, role, 3033, 1)
	if e != nil || !active || item.Quantity != balances[0]+1 {
		t.Fatal(item, e)
	}
	item, e = debitSharedCN(ctx, tx, role, 363, 3033, 1)
	if e != nil || item.Quantity != balances[0] {
		t.Fatal(item, e)
	}
	if e = tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	var secondCount int
	if e = s.db.QueryRow("SELECT count(*) FROM account_materials_cn WHERE account=(SELECT account FROM characters WHERE id=?)", role).Scan(&secondCount); e != nil || secondCount != 0 {
		t.Fatal(secondCount, e)
	}
	rules := &catalog.AccountVaultRules{RequiredLevel: 1}
	lookup := func(id uint32) (catalog.Item, bool) { return catalog.Item{ID: id}, true }
	s.ConfigureMigratedVaultCN(rules, lookup)
	before, e := s.AccountVault(ctx, role, rules, lookup)
	if e != nil {
		t.Fatal(e)
	}
	page, e := s.VaultPage(ctx, role, AccountVaultSpace)
	if e != nil || page.Capacity != before.Capacity || page.Gold != before.Gold || len(page.Items) != len(before.Items) {
		t.Fatal(page, e)
	}
	for n, item := range before.Items {
		if item.ID != page.Items[n].ID || item.Template != page.Items[n].Template || !bytes.Equal(item.State, page.Items[n].State) {
			t.Fatal("vault item mismatch", n)
		}
	}
	var exists bool
	if e = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='cn_account_vaults')").Scan(&exists); e != nil {
		t.Fatal(e)
	}
	if exists {
		if e = s.db.QueryRow("SELECT count(*) FROM cn_account_vaults WHERE account=(SELECT account FROM characters WHERE id=?)", role).Scan(&secondCount); e != nil || secondCount != 0 {
			t.Fatal(secondCount, e)
		}
	}

	t.Logf("actual copy: %d materials, vault %d slots, %d items, unchanged shared and vault state", len(rows), page.Capacity, len(page.Items))
}
