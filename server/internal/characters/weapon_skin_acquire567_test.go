package characters

import (
	"dnflocal/internal/catalog"
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"
)

func TestWeaponSkinAcquire567Transaction(t *testing.T) {
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e := Open(filepath.Join(t.TempDir(), "acquire.db"))
	check(e)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	a, e := s.Create(ctx, "WeaponA", 0, make([]byte, 12))
	check(e)
	b, e := s.Create(ctx, "WeaponB", 0, make([]byte, 12))
	check(e)
	const weapon uint32 = 101040834
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint16(raw, 9)
	binary.LittleEndian.PutUint32(raw[2:], weapon)
	r, e := s.db.ExecContext(ctx, "INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,9,?,0,'fixture-weapon')", a.ID, weapon)
	check(e)
	id, e := r.LastInsertId()
	check(e)
	_, e = s.db.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,'fixture')", id, a.ID, raw)
	check(e)
	_, e = s.db.ExecContext(ctx, "INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,121,490704411,2)", a.ID)
	check(e)
	request := WeaponSkinForge567{Role: a.ID, SourceID: id, SourceSlot: 9, SourceTemplate: weapon, SourceBefore: raw, Recipe: 2, MoldSlot: 121, MoldTemplate: 490704411, MoldBefore: 2, OperationKey: "fixture", RequestHash: make([]byte, 32)}
	product, replayed, e := s.ForgeWeaponSkin567(ctx, request)
	check(e)
	if replayed || product.Template != 10308800 {
		t.Fatalf("product %+v replay=%v", product, replayed)
	}
	skin, ok := WeaponSkinProductSource567(product.Template, product.State)
	if !ok || skin != weapon {
		t.Fatal("source metadata lost")
	}
	_, replayed, e = s.ForgeWeaponSkin567(ctx, request)
	check(e)
	if !replayed {
		t.Fatal("duplicate forge")
	}
	move, e := s.MoveBagSlotsWith(ctx, a.ID, product.Slot, product.Slot+1, product.Template, 0, 1, func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[waste]", Stackable: true}, true
	})
	check(e)
	if move.Rows[1].ID != product.ID || !move.Present[1] {
		t.Fatal("unique move lost instance")
	}
	product = move.Rows[1]
	if src, ok := WeaponSkinProductSource567(product.Template, product.State); !ok || src != weapon {
		t.Fatal("unique move lost weapon metadata")
	}
	allowed := func(v uint32) bool { return v == weapon }
	state, e := s.WeaponSkins567(ctx, a.ID, allowed)
	check(e)
	if len(state.Owned) != 0 {
		t.Fatal("ownership prematurely granted")
	}
	_, _, e = s.RegisterWeaponSkin567(ctx, a.ID, product.ID, product.Slot, product.Template, product.State, func(uint32) bool { return false })
	if e == nil {
		t.Fatal("ineligible registration accepted")
	}
	state, duplicate, e := s.RegisterWeaponSkin567(ctx, a.ID, product.ID, product.Slot, product.Template, product.State, allowed)
	check(e)
	if duplicate || !slices.Equal(state.Owned, []uint32{weapon}) || state.Selected != 0 {
		t.Fatalf("register %+v dup=%v", state, duplicate)
	}
	_, duplicate, e = s.RegisterWeaponSkin567(ctx, a.ID, product.ID, product.Slot, product.Template, product.State, allowed)
	check(e)
	if !duplicate {
		t.Fatal("duplicate not detected")
	}
	state, e = s.WeaponSkins567(ctx, b.ID, allowed)
	check(e)
	if len(state.Owned) != 0 {
		t.Fatal("other role inherited")
	}
	state, e = s.SelectWeaponSkin567(ctx, a.ID, weapon, allowed)
	check(e)
	if state.Selected != weapon {
		t.Fatal("selection unavailable")
	}
	var quantity, count int
	check(s.db.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=121", a.ID).Scan(&quantity))
	check(s.db.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE id IN (?,?)", id, product.ID).Scan(&count))
	if quantity != 1 || count != 0 {
		t.Fatal("consumption mismatch")
	}
}
