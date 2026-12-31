package characters

import (
	"errors"
	"maps"
	"testing"
)

func TestSewing567ChecksBothStacksAndReplays(t *testing.T) {
	ctx := t.Context()
	s, role := boosterStore(t)
	_, err := s.db.Exec(`INSERT INTO stackable_items VALUES
		(?,101,490720605,2),(?,129,490720606,4),(?,130,490720606,1),(?,131,42,99),(?,65,490720623,3)`, role, role, role, role, role)
	if err != nil {
		t.Fatal(err)
	}
	before := stackSlots(t, s, role)
	draws := 0
	pick := func() (BoosterReward, error) {
		draws++
		return BoosterReward{Template: 490720623, Count: 1, Stackable: true, StackLimit: 100}, nil
	}
	for _, bad := range []struct {
		slot, thread uint16
		count        uint32
	}{{101, 129, 0}, {101, 129, 101}, {101, 129, 3}, {101, 101, 1}, {101, 131, 1}, {101, 128, 1}, {65, 129, 1}, {0, 129, 1}} {
		if _, e := s.UseSewing567(ctx, role, "single", bad.slot, bad.thread, bad.count, pick); e == nil {
			t.Fatal("invalid request", bad)
		}
	}
	if _, e := s.UseSewing567(ctx, role, "single", 101, 130, 1, pick); !errors.Is(e, ErrInsufficientStack) {
		t.Fatal("spent from a different stack", e)
	}
	if draws != 0 || !maps.Equal(stackSlots(t, s, role), before) {
		t.Fatal("charged before checks")
	}
	for i := 0; i < 2; i++ {
		rows, e := s.UseSewing567(ctx, role, "single", 101, 129, 2, pick)
		if e != nil || len(rows) != 2 || draws != 2 {
			t.Fatal("draw count", draws, e)
		}
		for _, r := range rows {
			if r.Slot != 65 || r.Template != 490720623 || r.Quantity != 1 {
				t.Fatal("merged count leaked into result", r)
			}
		}
	}
	if _, e := s.UseSewing567(ctx, role, "single", 101, 130, 2, pick); e == nil {
		t.Fatal("conflicting replay")
	}
	want := map[uint16][2]uint32{65: {490720623, 5}, 130: {490720606, 1}, 131: {42, 99}}
	if got := stackSlots(t, s, role); !maps.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestSewing567MixedBatchRollbackAndRetry(t *testing.T) {
	ctx := t.Context()
	s, role := boosterStore(t)
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES(?,3,490720605,2),(?,8,490720606,4)`, role, role); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`WITH RECURSIVE f(n) AS (SELECT 0 UNION ALL SELECT n+1 FROM f WHERE n<31)
		INSERT INTO stackable_items SELECT ?,65+n,200+n,1 FROM f`, role); err != nil {
		t.Fatal(err)
	}
	before := stackSlots(t, s, role)
	draws := 0
	pick := func() (BoosterReward, error) {
		draws++
		if draws%2 == 1 {
			return BoosterReward{Template: 401590374, Count: 1, Avatar: true}, nil
		}
		return BoosterReward{Template: 490720623, Count: 1, Stackable: true}, nil
	}
	if _, e := s.UseSewing567(ctx, role, "batch", 3, 8, 2, pick); e == nil {
		t.Fatal("overfilled bag")
	}
	if !maps.Equal(before, stackSlots(t, s, role)) || draws != 2 {
		t.Fatal("failed batch changed source")
	}
	var avatars int
	if e := s.db.QueryRow("SELECT COUNT(*) FROM items WHERE character_id=? AND space=1", role).Scan(&avatars); e != nil || avatars != 0 {
		t.Fatal("first draw survived rollback", avatars, e)
	}
	if _, e := s.db.Exec("DELETE FROM stackable_items WHERE character_id=? AND slot=75", role); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		rows, e := s.UseSewing567(ctx, role, "batch", 3, 8, 2, pick)
		if e != nil || len(rows) != 2 || rows[0].Space != 1 || rows[1].Slot != 75 || draws != 4 {
			t.Fatal("retry after rollback", rows, draws, e)
		}
	}
}
