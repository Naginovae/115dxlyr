package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
)

func TestVaultRuleParsing(t *testing.T) {
	base := []pvf.Token{{Type: 3, Text: "[required level]"}, {Value: 60}, {Type: 3, Text: "[upgrade info]"}}
	for _, n := range []int32{1, 10000000, -1, 0, 100000, -1, 8, 100000000, -1, 0, 2000000, -1, 16, 150000000, -1, 0, 0, 100534, 24, 200000000, 3037, 4000, 0, -1} {
		base = append(base, pvf.Token{Value: n})
	}
	rules, e := parseAccountVault(Script{Cells: base})
	if e != nil || len(rules.Tiers) != 4 || rules.Minimum != 60 || rules.Tiers[0].Cost != 100000 || rules.Tiers[2].Commodity != 100534 || rules.Tiers[3].Count != 4000 {
		t.Fatal(rules, e)
	}
	for _, at := range []int{1, 3, 4, 7, 9, 20, 24} {
		bad := append([]pvf.Token(nil), base...)
		bad[at].Value = 0
		if _, e = parseAccountVault(Script{Cells: bad}); e == nil {
			t.Fatalf("invalid tier accepted at %d", at)
		}
	}
}

func TestVaultBinding(t *testing.T) {
	s := Script{Cells: []pvf.Token{{Type: 3, Text: "[attach type]"}, {Type: 6, Text: "[trade]"}}}
	if CanDepositVaultScript(s, true, true) || !CanDepositVaultScript(s, true, false) {
		t.Fatal("role bound item moved")
	}
	s.Cells = append(s.Cells, pvf.Token{Type: 3, Text: "[trade limit]"}, pvf.Token{Value: 1}, pvf.Token{Type: 6, Text: "[account]"})
	if !CanDepositVaultScript(s, true, true) {
		t.Fatal("account trade limit")
	}
	s.Cells = append(s.Cells, pvf.Token{Type: 3, Text: "[cannot put in cargo]"})
	if CanDepositVaultScript(s, true, false) || CanDepositVaultScript(s, true, true) {
		t.Fatal("forbidden item")
	}
}

func TestVaultCNSource(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to CN script cache")
	}
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		cache = filepath.Join(dir, "scripts.db")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	shop, e := LoadCeraShop(filepath.Join(dir, "cerashop.json"), a.Snapshot().Checksum)
	if e != nil {
		t.Fatal(e)
	}
	rules, e := ImportCNVault(a, shop)
	if e != nil {
		t.Fatal(e)
	}
	if len(rules.Tiers) != 31 || rules.Minimum != 60 || rules.Tiers[2].Template != 2681921 || rules.Tiers[30].Slots != 240 {
		t.Fatal("unexpected CN rules")
	}
	for _, row := range rules.Tiers {
		if row.Commodity != 0 && row.Template == 0 {
			t.Fatal("missing commodity", row.Commodity)
		}
	}
	tickets, e := ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	if tickets.VaultTicketAction(2660237) != "[upgrade cargo]" || tickets.VaultTicketAction(10345512) != "[upgrade second cargo]" || tickets.VaultTicketAction(10318919) != "[upgrade account cargo]" {
		t.Fatal("step ticket missing")
	}
	for _, id := range []uint32{2660237, 57, 10333160, 10333174, 2681921, 490702639} {
		if e = tickets.CheckVaultTicket(id, 115); e != nil {
			t.Fatal(id, e)
		}
	}
}
