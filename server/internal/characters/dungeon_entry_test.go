package characters

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func dungeonEntryStore(t *testing.T, fatigue uint16) (*Store, int64) {
	t.Helper()
	ctx := t.Context()
	s, err := Open(filepath.Join(t.TempDir(), "entry.db"), Policy{InitialFatigue: fatigue})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := s.Create(ctx, "Entry", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	return s, role.ID
}

func TestDungeonEntryPrioritySplitStacksAndReplay(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES
		(?,121,100,7),(?,128,101,2),(?,65,101,1),(?,147,200,2),(?,148,200,5),(?,149,300,1)`,
		role, role, role, role, role, role); err != nil {
		t.Fatal(err)
	}
	costs := []DungeonEntryCost{
		{Amount: 5, Alternatives: []DungeonEntryMaterial{{Template: 101}, {Template: 100}}},
		{Amount: 3, Alternatives: []DungeonEntryMaterial{{Template: 200}}},
	}
	out, err := s.ChargeDungeonEntry(ctx, role, "split", 8, costs)
	want := []Item{
		{Slot: 65, Template: 101}, {Slot: 121, Template: 100, Quantity: 5},
		{Slot: 128, Template: 101}, {Slot: 147, Template: 200}, {Slot: 148, Template: 200, Quantity: 4},
	}
	if err != nil || !out.Charged || out.Used != 8 || out.Limit != 156 || out.Spent != 8 || !reflect.DeepEqual(out.Items, want) {
		t.Fatalf("receipt %+v, err %v", out, err)
	}
	if _, _, _, err = s.SpendFatigue(ctx, role, "other", 1); err != nil {
		t.Fatal(err)
	}
	out, err = s.ChargeDungeonEntry(ctx, role, "split", 8, costs)
	if err != nil || out.Charged || out.Used != 9 || out.Spent != 0 || len(out.Items) != 0 {
		t.Fatalf("replay %+v, err %v", out, err)
	}
	got, err := s.Items(ctx, role)
	if err != nil || !reflect.DeepEqual(got, []Item{want[1], want[4], {Slot: 149, Template: 300, Quantity: 1}}) {
		t.Fatalf("inventory %+v, err %v", got, err)
	}
}

func TestDungeonEntryShortageDoesNotReserveOrDebit(t *testing.T) {
	s, role := dungeonEntryStore(t, 8)
	ctx := t.Context()
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ensureVaultTables(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO vault_stackables VALUES(?,0,200,9)`, role); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,121,100,3),(?,122,201,1),(?,121,200,9)`, role, role, other.ID); err != nil {
		t.Fatal(err)
	}
	costs := []DungeonEntryCost{
		{Amount: 3, Alternatives: []DungeonEntryMaterial{{Template: 100}}},
		{Amount: 4, Alternatives: []DungeonEntryMaterial{{Template: 201}, {Template: 200, Name: "入场券"}}},
		{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 300}}},
	}
	before, err := s.Items(ctx, role)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.ChargeDungeonEntry(ctx, role, "retry", 8, costs)
	var denied *DungeonEntryDenied
	if !errors.As(err, &denied) || !strings.Contains(err.Error(), "入场券（ID 200）还缺 3 个") ||
		!strings.Contains(err.Error(), "材料（ID 300）还缺 1 个") || out.Charged || len(out.Items) != 0 {
		t.Fatalf("receipt %+v, err %v", out, err)
	}
	after, err := s.Items(ctx, role)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("inventory changed on refusal: %+v, err %v", after, err)
	}
	if used, _, err := s.FatigueState(ctx, role); err != nil || used != 0 {
		t.Fatalf("fatigue after refusal %d, err %v", used, err)
	}
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,123,200,3),(?,124,300,1)`, role, role); err != nil {
		t.Fatal(err)
	}
	if out, err = s.ChargeDungeonEntry(ctx, role, "retry", 8, costs); err != nil || !out.Charged || out.Spent != 8 || len(out.Items) != 4 {
		t.Fatalf("retry %+v, err %v", out, err)
	}
}

func TestDungeonEntryLastPointAndNoFatigueCost(t *testing.T) {
	s, role := dungeonEntryStore(t, 9)
	ctx := t.Context()
	if _, err := s.ChargeDungeonEntry(ctx, role, "full", 8, nil); err != nil {
		t.Fatal(err)
	}
	out, err := s.ChargeDungeonEntry(ctx, role, "last", 8, nil)
	if err != nil || out.Spent != 1 || out.Used != 9 || !out.Charged {
		t.Fatalf("last point %+v, err %v", out, err)
	}
	if out, err = s.ChargeDungeonEntry(ctx, role, "last", 8, nil); err != nil || out.Charged || out.Used != 9 {
		t.Fatalf("last point replay %+v, err %v", out, err)
	}
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,121,100,2)`, role); err != nil {
		t.Fatal(err)
	}
	costs := []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 100}}}}
	out, err = s.ChargeDungeonEntry(ctx, role, "empty", 8, costs)
	var denied *DungeonEntryDenied
	if !errors.As(err, &denied) || !strings.Contains(err.Error(), "疲劳") || !strings.Contains(err.Error(), "还缺 1 点") || out.Charged {
		t.Fatalf("exhausted %+v, err %v", out, err)
	}
	out, err = s.ChargeDungeonEntry(ctx, role, "ticket-only", 0, costs)
	if err != nil || !out.Charged || out.Spent != 0 || out.Used != 9 || len(out.Items) != 1 || out.Items[0].Quantity != 1 {
		t.Fatalf("material-only %+v, err %v", out, err)
	}
	if out, err = s.ChargeDungeonEntry(ctx, role, "ticket-only", 0, costs); err != nil || out.Charged {
		t.Fatalf("material-only replay %+v, err %v", out, err)
	}
	var sum int
	if err = s.db.QueryRow(`SELECT sum(amount) FROM fatigue_events WHERE character_id=?`, role).Scan(&sum); err != nil || sum != 9 {
		t.Fatalf("recorded fatigue %d, err %v", sum, err)
	}
}

func TestDungeonEntryRetainedPassOnlyWaivesItsOwnCost(t *testing.T) {
	s, role := dungeonEntryStore(t, 40)
	ctx := t.Context()
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES(?,65,910,1),(?,121,10362429,50),(?,122,200,2)`, role, role, role); err != nil {
		t.Fatal(err)
	}
	costs := []DungeonEntryCost{
		{Amount: 49, Alternatives: []DungeonEntryMaterial{{Template: 10362429}}, RetainedPasses: []uint32{909, 910}},
		{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 200}}},
	}
	for i, run := range []string{"pass-first", "pass-second"} {
		out, err := s.ChargeDungeonEntry(ctx, role, run, 8, costs)
		if err != nil || !out.Charged || out.Spent != 8 || out.Used != uint16(8*(i+1)) ||
			len(out.Items) != 1 || out.Items[0].Slot != 122 || out.Items[0].Quantity != uint32(1-i) {
			t.Fatalf("pass run %d receipt %+v, err %v", i, out, err)
		}
	}
	items, err := s.Items(ctx, role)
	if err != nil || !reflect.DeepEqual(items, []Item{{Slot: 65, Template: 910, Quantity: 1}, {Slot: 121, Template: 10362429, Quantity: 50}}) {
		t.Fatalf("pass or waived ticket consumed: %+v, err %v", items, err)
	}
	// A pass moved out of the bag before a new run cannot waive its cost.
	if _, err = s.db.Exec(`DELETE FROM stackable_items WHERE character_id=? AND slot=65`, role); err != nil {
		t.Fatal(err)
	}
	out, err := s.ChargeDungeonEntry(ctx, role, "pass-removed", 8, costs[:1])
	if err != nil || !out.Charged || out.Spent != 8 || out.Used != 24 ||
		len(out.Items) != 1 || out.Items[0].Slot != 121 || out.Items[0].Quantity != 1 {
		t.Fatalf("removed pass still waived cost: %+v, err %v", out, err)
	}
}

func TestDungeonEntryLateFailureRollsBack(t *testing.T) {
	s, role := dungeonEntryStore(t, 20)
	ctx := t.Context()
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES(?,121,100,1)`, role); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER refuse_fatigue BEFORE UPDATE OF fatigue_used ON characters
		BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	costs := []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 100}}}}
	out, err := s.ChargeDungeonEntry(ctx, role, "failed", 8, costs)
	if err == nil || out.Charged || len(out.Items) != 0 {
		t.Fatalf("failed transaction %+v, err %v", out, err)
	}
	if _, err = s.db.Exec("DROP TRIGGER refuse_fatigue"); err != nil {
		t.Fatal(err)
	}
	if out, err = s.ChargeDungeonEntry(ctx, role, "failed", 8, costs); err != nil || !out.Charged || out.Used != 8 || len(out.Items) != 1 || out.Items[0].Quantity != 0 {
		t.Fatalf("retry after rollback %+v, err %v", out, err)
	}
}

func TestDungeonEntryConcurrentRetries(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES(?,121,100,10)`, role); err != nil {
		t.Fatal(err)
	}
	costs := []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 100}}}}
	var wg sync.WaitGroup
	var receipts [8]DungeonEntryReceipt
	for i := range receipts {
		wg.Go(func() {
			out, err := s.ChargeDungeonEntry(ctx, role, "simultaneous", 8, costs)
			if err != nil {
				t.Errorf("entry %d failed: %v", i, err)
			}
			receipts[i] = out
		})
	}
	wg.Wait()
	n := 0
	for _, out := range receipts {
		if out.Charged {
			n++
		}
	}
	items, err := s.Items(ctx, role)
	if err != nil || n != 1 || len(items) != 1 || items[0].Quantity != 9 {
		t.Fatalf("charges %d, inventory %+v, err %v", n, items, err)
	}
}

func TestDungeonEntryReplaySurvivesReopenAndDailyReset(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "daily.db")
	policy := Policy{InitialFatigue: 8, DailyFatigueReset: &FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480}}
	s, err := Open(path, policy)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := s.Create(ctx, "DailyEntry", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO stackable_items VALUES(?,121,100,2)`, role.ID); err != nil {
		t.Fatal(err)
	}
	costs := []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 100}}}}
	if out, err := s.ChargeDungeonEntry(ctx, role.ID, "before", 8, costs); err != nil || !out.Charged || out.Used != 8 {
		t.Fatalf("initial receipt %+v, err %v", out, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path, policy)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err = reopened.RefreshDailyFatigue(ctx, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if out, err := reopened.ChargeDungeonEntry(ctx, role.ID, "before", 8, costs); err != nil || out.Charged || out.Used != 0 || len(out.Items) != 0 {
		t.Fatalf("old run charged after daily reset %+v, err %v", out, err)
	}
	if out, err := reopened.ChargeDungeonEntry(ctx, role.ID, "after", 8, costs); err != nil || !out.Charged || out.Used != 8 ||
		len(out.Items) != 1 || out.Items[0].Quantity != 0 {
		t.Fatalf("new run %+v, err %v", out, err)
	}
}
