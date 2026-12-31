package catalog

import (
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/pvf"
)

func TestOdysseyShop567PricesAndRefunds(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		cache = filepath.Join("..", "..", "catalogs", "cn-permanent", "scripts-conquest.db")
		if _, err := os.Stat(cache); os.IsNotExist(err) {
			t.Skip("requires CN script cache")
		}
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	all, err := LoadShops(filepath.Join(filepath.Dir(cache), "shops.json"), a.Snapshot().Checksum)
	if err != nil {
		t.Fatal(err)
	}
	shop, err := LoadOdysseyShop567(a, all)
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct{ slot, id, material, cost, units, limit uint32 }{
		{0, 10417797, 10418036, 60, 1, 0}, {1, 10417798, 10418036, 100, 1, 0},
		{2, 10417799, 10418035, 60, 1, 0}, {3, 10417800, 10418035, 100, 1, 0},
		{4, 10419343, 10418036, 10, 1, 3}, {5, 10419343, 10418035, 5, 1, 3},
		{7, 10419745, 10418036, 8, 1, 0}, {8, 10419745, 10418035, 3, 1, 0},
		{9, 10418028, 10418036, 1, 1, 0}, {10, 10418028, 10418035, 1, 3, 0},
		{11, 10418029, 10418036, 2, 1, 0}, {12, 10418029, 10418035, 2, 2, 0},
		{13, 10419351, 10417797, 1, 1, 0}, {14, 10419523, 10417798, 1, 1, 0},
		{15, 10419352, 10417799, 1, 1, 0}, {16, 10419524, 10417800, 1, 1, 0},
	}
	if len(shop.rows) != len(rows) {
		t.Fatal("unexpected slots", len(shop.rows))
	}
	for _, r := range rows {
		o, ok := shop.Offer(r.slot, r.id)
		if !ok || o.Cost.Template != r.material || o.Cost.Amount != r.cost || o.Units != r.units || o.Limit != r.limit {
			t.Fatalf("row %+v got %+v", r, o)
		}
		if _, ok = shop.Offer(r.slot, r.id+1); ok {
			t.Fatal("wrong template accepted", r)
		}
	}
}
