package characters

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

func TestReviveCoinPriorityBalanceAndReplay(t *testing.T) {
	s, role := dungeonEntryStore(t, 30)
	ctx := t.Context()
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES
		(?,68,1,1),(?,65,1,2),(?,1,1,1),(?,2,42,8)`, role, role, role, role); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SpendReviveCoin(ctx, role, "one", 0); err == nil {
		t.Fatal("accepted a revive before any death")
	}
	spend := func(run string, generation uint32, charged bool, slot uint16, quantity, remaining uint32) {
		t.Helper()
		got, err := s.SpendReviveCoin(ctx, role, run, generation)
		if err != nil || got.Charged != charged || got.Item.Slot != slot ||
			got.Item.Template != 1 || got.Item.Quantity != quantity || got.Remaining != remaining {
			t.Fatalf("run %s death %d: %+v, %v", run, generation, got, err)
		}
	}
	spend("one", 1, true, 1, 0, 3)
	spend("one", 1, false, 1, 0, 3)
	spend("one", 2, true, 65, 1, 2)
	spend("one", 3, true, 65, 0, 1)
	spend("one", 2, false, 65, 0, 1)
	spend("two", 1, true, 68, 0, 0)
	spend("two", 1, false, 68, 0, 0)
	if _, err := s.SpendReviveCoin(ctx, role, "two", 2); !errors.Is(err, ErrNoReviveCoin) {
		t.Fatalf("expected shortage: %v", err)
	}
	items, err := s.Items(ctx, role)
	if err != nil || len(items) != 1 || items[0].Template != 42 || items[0].Quantity != 8 {
		t.Fatalf("depleted stacks or booster changed: %+v, %v", items, err)
	}
}

func TestReviveCoinIsolationAndRetry(t *testing.T) {
	s, role := dungeonEntryStore(t, 30)
	ctx := t.Context()
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ensureVaultTables(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO vault_stackables VALUES(?,0,1,9)`, role); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,65,1,3),(?,66,42,10)`, other.ID, role); err != nil {
		t.Fatal(err)
	}
	if out, err := s.SpendReviveCoin(ctx, role, "run", 1); !errors.Is(err, ErrNoReviveCoin) || out.Charged {
		t.Fatalf("accepted a vault, booster or another character's coin: %+v, %v", out, err)
	}
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,65,1,50)`, role); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]uint32{role: 49, other.ID: 2} {
		out, err := s.SpendReviveCoin(ctx, id, "run", 1)
		if err != nil || !out.Charged || out.Item.Slot != 65 || out.Item.Quantity != want || out.Remaining != want {
			t.Fatalf("isolated charge for role %d: %+v, %v", id, out, err)
		}
	}
}

func TestReviveCoinRollbackAndConcurrentRetry(t *testing.T) {
	s, role := dungeonEntryStore(t, 30)
	ctx := t.Context()
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES(?,65,1,2)`, role); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER reject_revive AFTER UPDATE ON stackable_items
		BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if out, err := s.SpendReviveCoin(ctx, role, "run", 1); err == nil || out.Charged {
		t.Fatalf("failed transaction reported success: %+v, %v", out, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_revive"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var receipts [8]ReviveReceipt
	for i := range receipts {
		wg.Go(func() {
			out, err := s.SpendReviveCoin(ctx, role, "run", 1)
			if err != nil || out.Remaining != 1 || out.Item.Quantity != 1 {
				t.Errorf("concurrent retry %d: %+v, %v", i, out, err)
			}
			receipts[i] = out
		})
	}
	wg.Wait()
	charged := 0
	for _, receipt := range receipts {
		if receipt.Charged {
			charged++
		}
	}
	if charged != 1 {
		t.Fatalf("charged %d times", charged)
	}
}

func TestReviveCoinReplayAfterReopen(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "revive.sqlite")
	open := func() *Store {
		t.Helper()
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		if err = s.OpenGameplay(ctx); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	role, err := s.Create(ctx, "Revive", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,65,1,1)`, role.ID); err != nil {
		t.Fatal(err)
	}
	if out, err := s.SpendReviveCoin(ctx, role.ID, "old", 1); err != nil || !out.Charged || out.Remaining != 0 {
		t.Fatalf("first charge: %+v, %v", out, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,65,42,7),(?,66,1,5)`, role.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	out, err := s.SpendReviveCoin(ctx, role.ID, "old", 1)
	if err != nil || out.Charged || out.Remaining != 5 || out.Item.Slot != 65 || out.Item.Template != 42 || out.Item.Quantity != 7 {
		t.Fatalf("replay touched the new stack or returned a stale slot: %+v, %v", out, err)
	}
}
