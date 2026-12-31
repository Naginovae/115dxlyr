package characters

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestClaimHistory567(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", "catalogs", "cn-permanent")
	}
	cache := filepath.Join(dir, "scripts.db")
	if _, err := os.Stat(cache); os.IsNotExist(err) {
		t.Skip("set DNF_TEST_CATALOG_DIR for CN scripts")
	}
	a, err := pvf.OpenScriptCache(cache)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	h, err := catalog.LoadHistoryShop567(filepath.Join(dir, "history-shop-56715.json"), tickets)
	check(err)
	s, err := Open(filepath.Join(t.TempDir(), "history.db"))
	check(err)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	r, err := s.Create(ctx, "ClaimA", 0, make([]byte, 12))
	check(err)
	sibling, err := s.Create(ctx, "ClaimB", 0, make([]byte, 12))
	check(err)
	p := h[9109151]
	forged := p
	forged.Count = 9
	if _, _, err := s.ClaimHistory567(ctx, r.ID, forged); err == nil {
		t.Fatal("accepted altered count")
	}
	for i := 0; i < 32; i++ {
		_, err := s.GrantBagItem(ctx, r.ID, fmt.Sprintf("filler-%d", i), 800000+uint32(i), 1, 1, "[waste]")
		check(err)
	}
	if _, _, err := s.ClaimHistory567(ctx, r.ID, p); err == nil {
		t.Fatal("accepted full inventory")
	}
	row, fresh, err := s.ClaimHistory567(ctx, sibling.ID, p)
	check(err)
	if !fresh || row.Template != p.ItemID || row.Quantity != 1 || row.Slot != 65 {
		t.Fatal("failure spent claim", row)
	}
	for _, role := range []int64{sibling.ID, r.ID} {
		row, fresh, err := s.ClaimHistory567(ctx, role, p)
		check(err)
		if fresh || row.Template != 0 {
			t.Fatal("duplicate delivery", role)
		}
	}
	other, err := s.Create(ctx, "ClaimC", 0, make([]byte, 12))
	check(err)
	_, err = s.db.ExecContext(ctx, "UPDATE characters SET account='other-account' WHERE id=?", other.ID)
	check(err)
	if _, fresh, err := s.ClaimHistory567(ctx, other.ID, p); err != nil || !fresh {
		t.Fatal("other account blocked", err)
	}
}
