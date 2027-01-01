package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAccountAssetsActualMigrationSnapshot(t *testing.T) {
	p, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if p == "" || db == "" {
		t.Skip("actual source and read-only legacy snapshot")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	source, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	cloned := filepath.Join(t.TempDir(), "isolated.sqlite")
	if e = os.WriteFile(cloned, source, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(cloned)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	roles, e := s.List(ctx)
	if e != nil || len(roles) != 71 {
		t.Fatal(len(roles), e)
	}
	role := roles[0].ID
	if e = s.RestoreSharedMaterials(ctx, role, tickets.StackableDef); e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreSharedMaterials(ctx, roles[1].ID, tickets.StackableDef); e != nil {
		t.Fatal(e)
	}
	rows, _, e := s.SharedMaterialRows(ctx, role)
	if e != nil || len(rows) != 17 {
		t.Fatal(rows, e)
	}
	for _, r := range rows {
		var q uint32
		if e = s.db.QueryRow("SELECT count FROM legacy_account_material WHERE item_id=?", r.Template).Scan(&q); e != nil || q != r.Quantity {
			t.Fatal(r.Template, q, r.Quantity, e)
		}
	}
	var receipts int
	if e = s.db.QueryRow("SELECT count(*) FROM account_material_receipt").Scan(&receipts); e != nil || receipts != 33 {
		t.Fatal(receipts, e)
	}
	if e = s.RestoreLegacyOath567(ctx, role); e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreLegacyOath567(ctx, roles[1].ID); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.FixedZone("CN", 8*3600))
	state, e := s.OathProgress567(ctx, now)
	if e != nil || state.XP != 198645260 || len(state.Week) != 0 {
		t.Fatal(state, e)
	}
	state, e = s.OathProgress567(ctx, now.AddDate(0, 0, -2))
	if e != nil || state.XP != 198645260 || len(state.Week) != 4 {
		t.Fatal(state, e)
	}
	explorer, e := catalog.ImportExplorerWallet(a)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreExplorerWallet(ctx, role, explorer, now); e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreExplorerWallet(ctx, roles[1].ID, explorer, now); e != nil {
		t.Fatal(e)
	}
	w, e := s.ExplorerWalletState(ctx, roles[1].ID, explorer)
	if e != nil || len(w.Wallets) != 4 || w.Wallets[0].Points != 250 || w.Wallets[0].Remainder != 2632988 || w.Wallets[0].Checkpoint != 1234502632988 || w.Earned != 1234502712194 || w.Contribution != 1717115351166 || w.Level != 43 {
		t.Fatal("wallet values changed", w.Level, w.Earned, w.Contribution, w.Wallets, e)
	}
	if _, e = s.BuyExplorerWallet(ctx, role, 0, 10327304, 1, "test-explorer-purchase", explorer, tickets.StackableDef, now, false); e == nil {
		t.Fatal("unverified transport spent")
	}
	if _, e = s.BuyExplorerWallet(ctx, role, 0, 10327304, 1, "test-explorer-purchase", explorer, tickets.StackableDef, now, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.BuyExplorerWallet(ctx, role, 0, 10327304, 1, "test-explorer-purchase", explorer, tickets.StackableDef, now, true); e != nil {
		t.Fatal(e)
	}
	w, e = s.ExplorerWalletState(ctx, roles[1].ID, explorer)
	if e != nil || w.Wallets[0].Points != 249 {
		t.Fatal("duplicate or wrong wallet debit", w.Wallets, e)
	}
	t.Log("isolated real snapshot: 71 roles, 17 exact shared balances,33 grant receipts, legacy season baseline+weekly, four explorer wallets and native atomic purchase")
}
