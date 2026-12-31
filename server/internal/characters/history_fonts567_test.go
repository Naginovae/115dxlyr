package characters

import (
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
)

func TestHistoryFonts567Transaction(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	store, err := Open(filepath.Join(t.TempDir(), "font.db"))
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	role, err := store.Create(ctx, "Font", 0, make([]byte, 12))
	check(err)
	const item, skin = 490037529, 400000064
	defs := map[uint32]catalog.HistoryFont567{item: {SkinID: skin}}
	row, err := store.GrantBagItem(ctx, role.ID, "font", item, 1, 0, "[waste]")
	check(err)
	_, err = store.db.ExecContext(ctx, `CREATE TRIGGER block_font BEFORE DELETE ON stackable_items
		BEGIN SELECT RAISE(ABORT,'test rollback'); END;`)
	check(err)
	if _, _, _, err = store.RegisterFont567(ctx, role.ID, row.Slot, defs, false); err == nil {
		t.Fatal("accepted failed consumption")
	}
	state, err := store.HistoryFonts567(ctx, role.ID)
	check(err)
	if len(state.Owned) != 0 {
		t.Fatal("registration survived rollback")
	}
	_, err = store.db.ExecContext(ctx, "DROP TRIGGER block_font")
	check(err)
	state, left, fresh, err := store.RegisterFont567(ctx, role.ID, row.Slot, defs, false)
	check(err)
	if !fresh || left.Quantity != 0 || len(state.Owned) != 1 || state.Owned[0] != skin {
		t.Fatalf("register: %+v %+v", state, left)
	}
	if _, _, _, err = store.RegisterFont567(ctx, role.ID, row.Slot, defs, false); err == nil {
		t.Fatal("empty slot accepted")
	}
	if err = store.SelectFont567(ctx, role.ID, 2, catalog.CumulativeFont567); err == nil {
		t.Fatal("wrong default font accepted")
	}
	check(store.SelectFont567(ctx, role.ID, 2, skin))
	var original string
	check(store.db.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=?", role.ID).Scan(&original))
	_, err = store.db.ExecContext(ctx, "UPDATE characters SET account='other-account' WHERE id=?", role.ID)
	check(err)
	state, err = store.HistoryFonts567(ctx, role.ID)
	check(err)
	if len(state.Owned) != 0 || state.Normal != catalog.NormalFont567 || store.SelectFont567(ctx, role.ID, 2, skin) == nil {
		t.Fatal("font selection leaked across accounts")
	}
	_, err = store.db.ExecContext(ctx, "UPDATE characters SET account=? WHERE id=?", original, role.ID)
	check(err)
	state, err = store.HistoryFonts567(ctx, role.ID)
	check(err)
	if len(state.Owned) != 1 || state.Normal != skin {
		t.Fatal("lost prior account selection")
	}
}
