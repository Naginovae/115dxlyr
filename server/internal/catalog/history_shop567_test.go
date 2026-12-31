package catalog

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/pvf"
)

func TestHistoryShop567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", "catalogs", "cn-permanent")
	}
	cache := filepath.Join(dir, "scripts.db")
	if _, err := os.Stat(cache); os.IsNotExist(err) {
		t.Skip("set DNF_TEST_CATALOG_DIR for CN scripts")
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := ImportUpgradeTicketCatalog(a)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "history-shop-56715.json")
	all, err := LoadHistoryShop567(p, tickets)
	if err != nil || len(all) != 639 {
		t.Fatal("history", len(all), err)
	}
	years := map[string]int{}
	counts := map[string]int{}
	for id, v := range all {
		if !v.Grantable567() || v.Source == "" || v.CommodityID != id {
			t.Fatal("invalid item", id)
		}
		years[v.ReleaseDate[:4]]++
		counts[v.Category]++
		v.ItemID++
		if v.Grantable567() {
			t.Fatal("altered grant accepted")
		}
	}
	if years["2025"] != 292 || years["2026"] != 347 || counts["时装"] != 169 || counts["宠物"] != 188 || counts["光环"] != 103 || counts["称号"] != 94 || counts["武器装扮"] != 51 || counts["伤害字体"] != 34 {
		t.Fatal(years, counts)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "invalid.json")
	for old, replacement := range map[string]string{"9109151": "9109530", "10403336": "10408733", "2025-01-12": "2024-01-12", "10403336.stk": "unknown.stk", "[booster selection]": "[material]", "count": "unknown"} {
		altered := bytes.Replace(b, []byte(old), []byte(replacement), 1)
		if bytes.Equal(altered, b) {
			t.Fatalf("missing test value %q", old)
		}
		if err := os.WriteFile(bad, altered, 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadHistoryShop567(bad, tickets); err == nil || got != nil {
			t.Fatalf("accepted invalid %s", old)
		}
	}
}
