package characters

import (
	"errors"
	"fmt"
	"testing"

	"dnflocal/internal/catalog"
)

func TestSellSelection567ZeroPriceIsPerInstance(t *testing.T) {
	s, role := sellStore(t)
	ctx := t.Context()
	const template, box = 100301826, 490044738
	src, err := s.GrantBagItem(ctx, role, "test:box", box, 1, 0, "[booster selection]")
	if err != nil {
		t.Fatal(err)
	}
	_, granted, err := s.UseSelection567(ctx, role, src.Slot, box, catalog.Item{ID: template, Kind: "[amulet]", MinimumLevel: 115})
	if err != nil || len(granted) != 1 {
		t.Fatalf("grant %v, err %v", granted, err)
	}
	items, err := s.Items(ctx, role)
	if err != nil || len(items) != 1 || len(items[0].State) != 212 {
		t.Fatalf("inventory %v, err %v", items, err)
	}
	selected := items[0]
	req := SellRequest{Entries: []SellEntry{{Slot: selected.Slot, Count: 1}}}
	// Same template, but only the origin or only the zero-price bit matches.
	for i, origin := range []string{"test:drop", fmt.Sprintf("selector567:%d:%d:1", role, box)} {
		item, err := s.Collect(ctx, role, origin, template, 1)
		if err != nil {
			t.Fatal(err)
		}
		state := append([]byte(nil), selected.State...)
		if i == 1 {
			state[187] &^= 2
		}
		if _, err = s.db.ExecContext(ctx, "INSERT INTO item_growth VALUES(?,?,?,?)", item.ID, role, state, "test"); err != nil {
			t.Fatal(err)
		}
		req.Entries = append(req.Entries, SellEntry{Slot: item.Slot, Count: 1})
	}
	// The second item fails pricing. The selected item and its flag must survive rollback.
	missing := errors.New("no price")
	if _, _, err = s.SellItems(ctx, role, req, func(uint32) (uint32, error) { return 0, missing }); !errors.Is(err, missing) {
		t.Fatalf("expected failed sale, got %v", err)
	}
	var calls int
	sold, balance, err := s.SellItems(ctx, role, req, func(uint32) (uint32, error) {
		calls++
		return 216, nil
	})
	if err != nil || len(sold) != 3 || sold[0].Unit != 0 || sold[1].Unit != 216 || sold[2].Unit != 216 || balance != 432 || calls != 2 {
		t.Fatalf("sold %+v, balance %d, price calls %d, err %v", sold, balance, calls, err)
	}
	var n int
	if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM item_growth WHERE item_id=?", selected.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("remaining selector states %d, err %v", n, err)
	}
}
