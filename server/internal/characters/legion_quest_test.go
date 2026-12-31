package characters

import "testing"

func TestLegionQuestProgressAtomic(t *testing.T) {
	store, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	const source = "test"
	if err := store.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.AcceptQuest(ctx, role, 23128, source, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.AcceptQuest(ctx, role, 26584, source, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ChargeLegionEntry(ctx, role, "master", 0, nil, LegionAdmission{Content: 107, Limit: 3, Week: "test"}); err != nil {
		t.Fatal(err)
	}
	record := func() (bool, error) {
		return store.RecordLegionQuestClear(ctx, role, source, 107, 2, "master", []uint16{23128, 26584, 26584})
	}
	check := func(first, second uint32) {
		t.Helper()
		rows, err := store.Quests(ctx, role, source)
		if err != nil || len(rows) != 2 || rows[0].Remaining != first || rows[1].Remaining != second {
			t.Fatalf("quest rows %v, %v", rows, err)
		}
	}
	if _, err := store.db.ExecContext(ctx, `CREATE TRIGGER reject_second BEFORE UPDATE ON quests WHEN OLD.quest_id=26584
 BEGIN SELECT RAISE(ABORT,'test rollback'); END`); err != nil {
		t.Fatal(err)
	}
	if changed, err := record(); changed || err == nil {
		t.Fatal("failed quest update did not abort")
	}
	check(1, 5)
	if _, err := store.db.ExecContext(ctx, "DROP TRIGGER reject_second"); err != nil {
		t.Fatal(err)
	}
	if changed, err := record(); !changed || err != nil {
		t.Fatal("retry after rollback", err)
	}
	check(0, 4)
	if changed, err := record(); changed || err != nil {
		t.Fatal("duplicate clear", err)
	}
	check(0, 4)
}
