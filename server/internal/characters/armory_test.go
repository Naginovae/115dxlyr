package characters

import (
	"slices"
	"testing"
)

func TestArmoryInitialOnlyOnceAndOwner(t *testing.T) {
	s, role := discardStore(t)
	ctx := t.Context()
	seed := []ArmoryCredit{{Template: 101, Count: 1, Maximum: 99}, {Template: 3, Count: 11, Maximum: 99}}
	want := []ArmoryStock{{Template: 3, Count: 11}, {Template: 101, Count: 1}}
	stock, holy, err := s.Armory(ctx, role, seed)
	if err != nil || holy != 0 || !slices.Equal(stock, want) {
		t.Fatalf("initial stock=%v holy=%d err=%v", stock, holy, err)
	}
	if _, err = s.db.Exec("UPDATE character_armory_item SET quantity=0 WHERE item_id=3"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE character_armory_state SET holy_part_set=16202"); err != nil {
		t.Fatal(err)
	}
	want[0].Count = 0
	stock, holy, err = s.Armory(ctx, role, seed)
	if err != nil || holy != 16202 || !slices.Equal(stock, want) {
		t.Fatalf("reopened stock=%v holy=%d err=%v", stock, holy, err)
	}
	other, err := s.Create(ctx, "Other", 16, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	stock, holy, err = s.Armory(ctx, other.ID, nil)
	if err != nil || len(stock) != 0 || holy != 0 {
		t.Fatalf("other character stock=%v holy=%d err=%v", stock, holy, err)
	}
	if _, _, err = s.Armory(ctx, other.ID+1, seed); err == nil {
		t.Fatal("unknown character accepted")
	}
}

func TestArmoryCapAndAtomicRejection(t *testing.T) {
	s, role := discardStore(t)
	ctx := t.Context()
	seed := []ArmoryCredit{{Template: 5, Count: 10, Maximum: 12}, {Template: 6, Count: 6, Maximum: 7}}
	if _, _, err := s.Armory(ctx, role, seed); err != nil {
		t.Fatal(err)
	}
	credit := func(batch []ArmoryCredit) error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = addArmoryTx(ctx, tx, role, batch); err != nil {
			return err
		}
		return tx.Commit()
	}
	// Existing quantities stay intact even if a newer script lowers the cap.
	if err := credit([]ArmoryCredit{{Template: 5, Count: 3, Maximum: 12}, {Template: 6, Count: 1, Maximum: 1}, {Template: 7, Count: 3, Maximum: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := credit([]ArmoryCredit{{Template: 99, Count: 1, Maximum: 1}, {Template: 99, Count: 1, Maximum: 1}}); err == nil {
		t.Fatal("accepted duplicate journal entries")
	}
	tooMany := make([]ArmoryCredit, ArmoryCapacity)
	for i := range tooMany {
		tooMany[i] = ArmoryCredit{Template: uint32(10 + i), Count: 1, Maximum: 1}
	}
	if err := credit(tooMany); err == nil {
		t.Fatal("accepted overflowing journal")
	}
	got, _, err := s.Armory(ctx, role, nil)
	want := []ArmoryStock{{Template: 5, Count: 12}, {Template: 6, Count: 6}, {Template: 7, Count: 1}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("stock=%v err=%v", got, err)
	}
}
