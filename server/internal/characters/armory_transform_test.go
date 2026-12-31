package characters

import (
	"encoding/binary"
	"testing"
)

func TestArmoryHolyFloor(t *testing.T) {
	s, role := discardStore(t)
	ctx := t.Context()
	base := make(map[uint32]uint32)
	for i := range uint32(132) {
		base[100+i] = 16201 + i/11
	}
	initial := []ArmoryCredit{{Template: 10, Count: 5, Maximum: 99}, {Template: 100, Count: 5, Maximum: 99}, {Template: 101, Count: 1, Maximum: 99}}
	stock, holy, err := s.ArmoryWithHoly(ctx, role, initial, base, nil)
	if err != nil || len(stock) != 3 || holy != 0 {
		t.Fatal(stock, holy, err)
	}
	if _, err = s.db.Exec("UPDATE character_armory_item SET quantity=0 WHERE item_id IN (10,101)"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE character_armory_state SET holy_part_set=16203"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		stock, holy, err = s.ArmoryWithHoly(ctx, role, nil, base, nil)
		if err != nil || holy != 16203 || len(stock) != 133 || stock[0].Count != 0 || stock[1].Count != 5 || stock[2].Count != 1 {
			t.Fatal(len(stock), holy, err)
		}
	}
}

func TestArmoryPaymentRollbackAtCap(t *testing.T) {
	s, role := discardStore(t)
	ctx := t.Context()
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectGold(ctx, role, "fund", 25000); err != nil {
		t.Fatal(err)
	}
	it, err := s.Collect(ctx, role, "receipt", 20, 53)
	if err != nil {
		t.Fatal(err)
	}
	initial := []ArmoryCredit{{Template: 20, Count: 1, Maximum: 1}, {Template: 21, Count: 1, Maximum: 1}}
	if _, _, err = s.Armory(ctx, role, initial); err != nil {
		t.Fatal(err)
	}
	change := func(items []Item, have map[uint32]uint32, current uint32) (ArmoryChange, error) {
		rep := ArmoryReplacement{Source: it, Target: 21, Stock: 21, Maximum: 1}
		binary.LittleEndian.PutUint16(rep.State[:], it.Slot)
		binary.LittleEndian.PutUint32(rep.State[2:], 21)
		return ArmoryChange{Replacements: []ArmoryReplacement{rep}, Gold: 25000}, nil
	}
	if err = s.ChangeArmoryOnce(ctx, role, "armory:1", []byte{1}, nil, nil, change); err == nil {
		t.Fatal("credited full armory")
	}
	gold, err := s.Gold(ctx, role)
	if err != nil || gold != 25000 {
		t.Fatal(gold, err)
	}
	stock, _, err := s.Armory(ctx, role, nil)
	if err != nil || len(stock) != 2 || stock[1].Count != 1 {
		t.Fatal(stock, err)
	}
	if _, err = s.db.Exec("UPDATE character_armory_item SET quantity=0 WHERE item_id=20"); err != nil {
		t.Fatal(err)
	}
	if err = s.ChangeArmoryOnce(ctx, role, "armory:1", []byte{1}, nil, nil, change); err != nil {
		t.Fatal(err)
	}
	gold, err = s.Gold(ctx, role)
	if err != nil || gold != 0 {
		t.Fatal(gold, err)
	}
}
