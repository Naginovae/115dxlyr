package characters

import (
	"bytes"
	"reflect"
	"testing"
)

func disjointOnceStore(t *testing.T) (*Store, int64, []Item) {
	t.Helper()
	ctx := t.Context()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := s.Create(ctx, "Disjoint", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	var src []Item
	for _, origin := range []string{"a", "b"} {
		it, err := s.Collect(ctx, role.ID, origin, 100345985, 45)
		if err != nil {
			t.Fatal(err)
		}
		src = append(src, it)
	}
	return s, role.ID, src
}

func TestDisjointOncePlacementAndReplay(t *testing.T) {
	s, role, src := disjointOnceStore(t)
	ctx := t.Context()
	if _, err := s.db.ExecContext(ctx, "INSERT INTO stackable_items VALUES(?,66,3037,1),(?,121,3037,9),(?,122,10404330,1),(?,123,3037,7)", role, role, role, role); err != nil {
		t.Fatal(err)
	}
	grants := []DisjointGrant{
		{3037, 10, 10, "[material]"},
		{10404330, 5, 20, "[material]"},
		{3037, 11, 10, "[material]"},
		{500, 1, 1, "[material expert job]"},
	}
	raw := []byte{1, 2, 3}
	out, replay, err := s.DisjointEquipmentOnce(ctx, role, "k", raw, src, grants, nil)
	if err != nil || replay {
		t.Fatal(err, replay)
	}
	want := map[uint16][3]uint32{121: {3037, 1, 10}, 123: {3037, 3, 10}, 124: {3037, 10, 10}, 125: {3037, 7, 7}, 122: {10404330, 5, 6}, 233: {500, 1, 1}}
	if len(out) != len(want) {
		t.Fatalf("rows %+v", out)
	}
	for _, row := range out {
		v := row.Item
		if want[v.Slot] != [3]uint32{v.Template, row.Count, v.Quantity} {
			t.Fatalf("incorrect delta %+v", row)
		}
		delete(want, v.Slot)
	}
	after, err := s.Items(ctx, role)
	if err != nil || len(after) != 7 || after[0].Slot != 66 || after[0].Quantity != 1 {
		t.Fatal(err, after)
	}
	// Reusing a consumed source slot for an identical template must not
	// make an old request remove the newly acquired instance.
	fresh, err := s.Collect(ctx, role, "replacement", src[0].Template, 45)
	if err != nil || fresh.Slot != src[0].Slot {
		t.Fatal(err, fresh)
	}
	if got, dup, err := s.LookupDisjoint(ctx, role, "k", raw); err != nil || !dup || !reflect.DeepEqual(got, out) {
		t.Fatal(err, dup, got)
	}
	if got, dup, err := s.DisjointEquipmentOnce(ctx, role, "k", raw, nil, nil, nil); err != nil || !dup || !reflect.DeepEqual(got, out) {
		t.Fatal(err, dup, got)
	}
	if _, _, err = s.DisjointEquipmentOnce(ctx, role, "k", []byte{4}, []Item{fresh}, grants, nil); err == nil {
		t.Fatal("request collision accepted")
	}
	if _, _, err = s.DisjointEquipmentOnce(ctx, role, "other", raw, src[:1], grants, nil); err == nil {
		t.Fatal("stale instance accepted")
	}
	var n int
	if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM items WHERE character_id=? AND id=?", role, fresh.ID).Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
}

func TestDisjointOnceArmoryAtomic(t *testing.T) {
	s, role, src := disjointOnceStore(t)
	ctx := t.Context()
	if _, _, err := s.Armory(ctx, role, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "CREATE TRIGGER stopjournal BEFORE INSERT ON character_armory_item BEGIN SELECT RAISE(ABORT,'fail'); END"); err != nil {
		t.Fatal(err)
	}
	credits := []ArmoryCredit{
		{Template: src[0].Template, Count: 1, Maximum: 10},
		{Template: src[1].Template, Count: 1, Maximum: 10},
	}
	grants := []DisjointGrant{{3037, 15, 0, "[material]"}}
	run := func() ([]DisjointResult, bool, error) {
		return s.DisjointEquipmentOnce(ctx, role, "journal", []byte{9, 10}, src, grants, credits)
	}
	if _, _, err := run(); err == nil {
		t.Fatal("armory write should fail")
	}
	if items, err := s.Items(ctx, role); err != nil || !reflect.DeepEqual(items, src) {
		t.Fatal("partial disjoint", items, err)
	}
	if _, err := s.db.ExecContext(ctx, "DROP TRIGGER stopjournal"); err != nil {
		t.Fatal(err)
	}
	if _, replay, err := run(); replay || err != nil {
		t.Fatal("receipt survived rollback", err)
	}
	if _, replay, err := run(); !replay || err != nil {
		t.Fatal("request not replayed", err)
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 1 || items[0].Quantity != 15 {
		t.Fatal("incorrect grant", items, err)
	}
	if stock, _, err := s.Armory(ctx, role, nil); err != nil || len(stock) != 1 || stock[0].Count != 2 {
		t.Fatal("incorrect armory", stock, err)
	}
}

func TestDisjointOnceFailureLeavesSourcesAndReceiptUntouched(t *testing.T) {
	for _, tc := range []string{"duplicate", "worn", "stale", "locked", "protected", "bound", "flag", "armory", "overflow", "full", "insert"} {
		t.Run(tc, func(t *testing.T) {
			s, role, src := disjointOnceStore(t)
			ctx := t.Context()
			raw := []byte{9, 10}
			grants := []DisjointGrant{{3037, 1, 10, "[material]"}}
			var credits []ArmoryCredit
			switch tc {
			case "duplicate":
				src[1] = src[0]
			case "worn":
				src[1].Space = 3
			case "stale", "locked", "protected", "bound", "flag":
				state := make([]byte, 212)
				state[map[string]int{"stale": 10, "locked": 96, "protected": 109, "bound": 13, "flag": 10}[tc]] = 0x80
				if _, err := s.db.ExecContext(ctx, "INSERT INTO item_growth VALUES (?,?,?,'now')", src[1].ID, role, state); err != nil {
					t.Fatal(err)
				}
				if tc != "stale" {
					src[1].State = bytes.Clone(state)
				}
			case "armory":
				credits = []ArmoryCredit{{Template: src[0].Template, Count: 3, Maximum: 5}}
			case "full":
				grants = append(grants, DisjointGrant{4000, 57, 1, "[material]"})
			case "overflow":
				grants = nil
				for i, kind := range []string{"[waste]", "[material]", "[material expert job]", "[quest]", "[avatar emblem]"} {
					grants = append(grants, DisjointGrant{uint32(3037 + i), 56, 1, kind})
				}
			case "insert":
				if _, err := s.db.ExecContext(ctx, "CREATE TRIGGER stopgrant BEFORE INSERT ON stackable_items BEGIN SELECT RAISE(ABORT,'fail'); END"); err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := s.DisjointEquipmentOnce(ctx, role, "bad", raw, src, grants, credits); err == nil {
				t.Fatal("invalid disjoint committed")
			}
			if _, ok, err := s.LookupDisjoint(ctx, role, "bad", raw); ok || err != nil {
				t.Fatal("failed transaction kept receipt", err)
			}
			after, err := s.Items(ctx, role)
			if err != nil || len(after) != 2 || after[0].ID == 0 || after[1].ID == 0 {
				t.Fatal(err, after)
			}
		})
	}
}
