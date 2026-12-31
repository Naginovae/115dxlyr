package characters

import (
	"bytes"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestOathEquipmentExchangeAndRelogin(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "oath.sqlite")
	open := func() *Store {
		t.Helper()
		db, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		if err = db.OpenGameplay(ctx); err != nil {
			db.Close()
			t.Fatal(err)
		}
		return db
	}
	s := open()
	defer func() { s.Close() }()
	r, err := s.Create(ctx, "equip", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	const plain, rare, oath, another = 100401596, 100401643, 100610072, 100610073
	state := bytes.Repeat([]byte{22}, 212)
	for i, id := range []int{plain, rare, oath, another, 999, 1} {
		exec("INSERT INTO items(id,character_id,space,slot,template,durability,origin) VALUES(?,?,0,?,?,0,?)", i+1, r.ID, 30+i, id, id)
	}
	exec("INSERT INTO item_growth VALUES(1,?,?,0)", r.ID, state)
	exec("INSERT INTO stackable_items VALUES(?,40,3037,5)", r.ID)
	lookup := func(id uint32) (catalog.Item, bool) {
		v := catalog.Item{ID: id, Kind: "[primer]", MinimumLevel: 115}
		switch id {
		case oath, another:
			v.Kind = "[oath]"
		case plain, rare:
			rarity := int32(3)
			if id == rare {
				rarity = 8
			}
			v.Source.Cells = []pvf.Token{{Type: 3, Text: "[rarity]"}, {Value: rarity}}
		case 999:
			v.Kind = "[weapon]"
		default:
			return catalog.Item{}, false
		}
		return v, true
	}
	items := func() []Item {
		t.Helper()
		a, e := s.Items(ctx, r.ID)
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	move := func(fs byte, f uint16, ts byte, to uint16, src, dst uint32, ok bool) EquipmentSwapResult {
		t.Helper()
		before := items()
		res, e := s.SwapOathEquipment(ctx, r.ID, fs, f, ts, to, src, dst, lookup)
		if (e == nil) != ok {
			t.Fatalf("%d/%d -> %d/%d: expected %t, %v", fs, f, ts, to, ok, e)
		}
		if !ok && !reflect.DeepEqual(before, items()) {
			t.Fatal("failed exchange modified inventory")
		}
		return res
	}
	move(0, 30, 3, 38, plain, 0, false)
	exec("UPDATE characters SET level=115 WHERE id=?", r.ID)
	move(0, 30, 3, 38, plain, 0, true)
	move(0, 30, 3, 38, plain, 0, false) // stale
	move(0, 31, 3, 45, rare, 0, false)
	move(0, 31, 3, 46, rare, 0, true)
	move(0, 32, 3, 48, oath, 0, false)
	move(0, 32, 3, 49, oath, 0, true)
	move(0, 33, 3, 49, another, rare, false)
	result := move(0, 33, 3, 49, another, 0, true)
	if !result.DestinationHad || result.DestinationMoved.ID != 3 || result.DestinationMoved.Slot != 33 || result.SourceMoved.ID != 4 {
		t.Fatal(result)
	}
	move(3, 38, 3, 46, plain, rare, false) // reverse rare placement invalid
	move(3, 38, 3, 47, plain, 0, true)
	move(3, 47, 3, 46, plain, rare, true)
	move(3, 47, 0, 40, rare, 0, false) // stackable collision
	move(3, 47, 0, 34, rare, 0, false) // blind target would equip weapon
	move(3, 47, 0, 35, rare, 0, false) // unknown template
	move(3, 47, 0, 65, rare, 0, false)
	move(3, 47, 0, 31, rare, 0, true)
	move(0, 31, 3, 47, rare, 0, true)
	before := items()
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	if after := items(); !reflect.DeepEqual(before, after) {
		t.Fatalf("reopened with modified state: %v", after)
	}
	found := false
	for _, i := range items() {
		if i.ID == 1 && i.Space == 3 && i.Slot == 46 && i.Template == plain && bytes.Equal(i.State, state) {
			found = true
		}
	}
	if !found {
		t.Fatal("lost stable item identity or growth state")
	}
	move(3, 46, 0, 30, plain, 0, true)
	move(3, 49, 0, 33, another, oath, true)
	if _, err = s.MoveBagSlotsWith(ctx, r.ID, 30, 33, plain, another, 1, lookup); err != nil {
		t.Fatal(err)
	}
	exec("CREATE TRIGGER stop_oath BEFORE UPDATE ON items WHEN NEW.space=3 BEGIN SELECT RAISE(ABORT,'rollback'); END")
	move(0, 30, 3, 49, another, oath, false)
}
