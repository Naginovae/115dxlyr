package characters

import (
	"testing"
	"time"
)

func TestOathClearReceiptsAndWeek567(t *testing.T) {
	ctx, store, role, _, _ := guildFixture(t)
	now := time.Date(2027, 1, 1, 13, 0, 0, 0, time.FixedZone("CN", 8*3600))
	for _, credit := range []struct {
		kind, source, sourceType, xp uint32
		run                          string
	}{
		{1, 100004463, 1, 30, "ordinary-a"},
		{1, 100004463, 1, 30, "ordinary-b"},
		{3, 107, 3, 30000, "legion"},
		{4, 14, 4, 5000, "raid"},
	} {
		applied, err := store.CreditOathClear567(ctx, role.ID, credit.kind, credit.source, credit.sourceType, credit.xp, credit.run, now)
		if err != nil || !applied {
			t.Fatalf("credit %s: %t, %v", credit.run, applied, err)
		}
		applied, err = store.CreditOathClear567(ctx, role.ID, credit.kind, credit.source, credit.sourceType, credit.xp, credit.run, now.AddDate(0, 0, 7))
		if err != nil || applied {
			t.Fatalf("replay %s: %t, %v", credit.run, applied, err)
		}
	}
	if _, err := store.CreditOathClear567(ctx, role.ID, 4, 15, 4, 5000, "raid", now); err == nil {
		t.Fatal("conflicting run accepted")
	}
	state, err := store.OathProgress567(ctx, now)
	if err != nil || state.XP != 35060 || len(state.Week) != 3 || state.Week[0].Count != 2 || state.Week[0].XP != 60 {
		t.Fatalf("season week: %+v, %v", state, err)
	}
	next, err := store.OathProgress567(ctx, now.AddDate(0, 0, 7))
	if err != nil || next.XP != state.XP || len(next.Week) != 0 {
		t.Fatalf("season reset: %+v, %v", next, err)
	}
}
