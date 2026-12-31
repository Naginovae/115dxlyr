package characters

import (
	"errors"
	"testing"
)

func TestLegionEntryAtomicWeeklyUsage(t *testing.T) {
	store, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	rule := LegionAdmission{Content: 101, Limit: 1, Week: "2026-12-24"}
	cost := []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 10362432, Name: "Ticket"}}}}
	var denied *DungeonEntryDenied
	if _, err := store.ChargeLegionEntry(ctx, role, "a", 8, cost, rule); !errors.As(err, &denied) {
		t.Fatal(err)
	}
	if n, err := store.LegionEntryCount(ctx, role, 101, rule.Week); n != 0 || err != nil {
		t.Fatal("reserved an unpaid attempt", n, err)
	}
	for i := 0; i < 2; i++ {
		r, err := store.ChargeLegionEntry(ctx, role, "a", 8, nil, rule)
		if err != nil || r.Used != 8 || r.Charged != (i == 0) {
			t.Fatal(r, err)
		}
	}
	if _, err := store.ChargeLegionEntry(ctx, role, "b", 8, nil, rule); !errors.As(err, &denied) {
		t.Fatal("exceeded weekly quota", err)
	}
	if n, err := store.LegionEntryCount(ctx, role, 101, rule.Week); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	rule.Week = "2026-12-31"
	if r, err := store.ChargeLegionEntry(ctx, role, "b", 8, nil, rule); err != nil || r.Used != 16 {
		t.Fatal(r, err)
	}
}
