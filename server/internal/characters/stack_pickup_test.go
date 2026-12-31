package characters

import "testing"

func TestPickupSplitStackCommitAndReplay(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	page := [2]uint16{289, 360}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO stackable_items VALUES(?,3,9005,3),(?,65,9005,1),(?,360,9005,2)", role, role, role); err != nil {
		t.Fatal(err)
	}
	// The partial quickbar and emblem stacks should fill before the first
	// unused page slot. A different bag's stack is not a valid destination.
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER abort_pickup BEFORE INSERT ON stackable_items
		WHEN NEW.slot=289 BEGIN SELECT RAISE(ABORT,'storage error'); END`); err != nil {
		t.Fatal(err)
	}
	pickup := func() ([]Item, error) { return s.CollectStackableCount(ctx, role, "ground", 9005, 6, 4, page) }
	if _, err := pickup(); err == nil {
		t.Fatal("accepted a partially failed transaction")
	}
	if got := stackSlots(t, s, role); len(got) != 3 || got[3][1] != 3 || got[360][1] != 2 {
		t.Fatal("partial grant", got)
	}
	if _, err := s.db.ExecContext(ctx, "DROP TRIGGER abort_pickup"); err != nil {
		t.Fatal(err)
	}
	items, err := pickup()
	if err != nil || len(items) != 3 || items[0].Slot != 3 || items[1].Slot != 360 || items[2].Slot != 289 {
		t.Fatal(items, err)
	}
	if _, err := pickup(); err != nil {
		t.Fatal(err)
	}
	if got := stackSlots(t, s, role); len(got) != 4 || got[3][1] != 4 || got[360][1] != 4 || got[289][1] != 3 || got[65][1] != 1 {
		t.Fatal("replayed or misplaced split stack", got)
	}
}
