package characters

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestArmoryCreateAtomic(t *testing.T) {
	s, role := discardStore(t)
	ctx := t.Context()
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectGold(ctx, role, "fund", 60000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectStackableCount(ctx, role, "soul", 300, 2, 100); err != nil {
		t.Fatal(err)
	}
	initial := []ArmoryCredit{{Template: 100, Count: 1, Maximum: 1}, {Template: 101, Count: 1, Maximum: 1}}
	if _, _, err := s.Armory(ctx, role, initial); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`WITH RECURSIVE seq(x) AS (SELECT 9 UNION ALL SELECT x+1 FROM seq WHERE x<63)
	INSERT INTO items(character_id,space,slot,template,durability,origin) SELECT ?,0,x,777,30,'fill-'||x FROM seq`, role); err != nil {
		t.Fatal(err)
	}
	change := ArmoryChange{Creations: []ArmoryCreation{{Template: 100, Durability: 60}, {Template: 101, Durability: 23}}, Gold: 60000,
		Materials: []DungeonEntryCost{{Amount: 2, Alternatives: []DungeonEntryMaterial{{Template: 300}}}}}
	calls := 0
	create := func(b byte) error {
		return s.ChangeArmoryOnce(ctx, role, "test-C2266", []byte{b}, nil, nil, func(_ []Item, _ map[uint32]uint32, _ uint32) (ArmoryChange, error) {
			calls++
			return change, nil
		})
	}
	assertUnchanged := func() {
		t.Helper()
		if gold, err := s.Gold(ctx, role); err != nil || gold != 60000 {
			t.Fatal(gold, err)
		}
		rows, _, err := s.Armory(ctx, role, nil)
		if err != nil || len(rows) != 2 || rows[0].Count != 1 || rows[1].Count != 1 {
			t.Fatal(rows, err)
		}
		var qty, count, receipts int
		err = s.db.QueryRow("SELECT quantity,(SELECT count(*) FROM items WHERE template IN (100,101)),(SELECT count(*) FROM item_use_replay) FROM stackable_items WHERE character_id=? AND template=300", role).Scan(&qty, &count, &receipts)
		if err != nil || qty != 2 || count != 0 || receipts != 0 {
			t.Fatal(qty, count, receipts, err)
		}
	}
	if err := create(1); !errors.Is(err, ErrArmoryCreateBagFull) {
		t.Fatal(err)
	}
	assertUnchanged()
	if _, err := s.db.Exec("DELETE FROM items WHERE character_id=? AND slot=10", role); err != nil {
		t.Fatal(err)
	}
	change.Creations[1].Template = 999
	if err := create(1); err == nil {
		t.Fatal("missing second stock was accepted")
	}
	assertUnchanged()
	change.Creations[1].Template = 101
	for range 2 {
		if err := create(1); err != nil {
			t.Fatal(err)
		}
	}
	if err := create(2); err == nil || calls != 3 {
		t.Fatalf("replay mismatch, %d plans, %v", calls, err)
	}
	if gold, err := s.Gold(ctx, role); err != nil || gold != 0 {
		t.Fatal(gold, err)
	}
	stock, _, err := s.Armory(ctx, role, initial)
	if err != nil || len(stock) != 2 || stock[0].Count != 0 || stock[1].Count != 0 {
		t.Fatal(stock, err)
	}
	items, err := s.Items(ctx, role)
	if err != nil {
		t.Fatal(err)
	}
	got := map[uint32]uint16{}
	for _, it := range items {
		if it.Template == 300 {
			t.Fatal("unconsumed material")
		}
		if it.Template != 100 && it.Template != 101 {
			continue
		}
		if it.Space != 0 || len(it.State) != 212 || it.State[123] != 0x80 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template ||
			binary.LittleEndian.Uint16(it.State) != it.Slot || binary.LittleEndian.Uint16(it.State[11:]) != it.Durability {
			t.Fatal(it)
		}
		got[it.Template] = it.Slot
	}
	if got[100] != 10 || got[101] != 64 {
		t.Fatal(got)
	}
}
