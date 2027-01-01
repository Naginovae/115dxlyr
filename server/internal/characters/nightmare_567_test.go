package characters

import (
	"dnflocal/internal/catalog"
	"fmt"
	"testing"
	"time"
)

func TestNightmareAtomicRecoveryAndKnownScore(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	admission := ConquestAdmission{Content: 32, CounterDungeon: 100004530}
	rule := catalog.Conquest{Content: 32, ActionPointDiePenalty: -50000, ActionPointKillMonster: 1000000, ActionPointPotionPenalty: -15000, ActionPointTimePenalty: -1, Stages: []catalog.ConquestStage{{DungeonID: 100004530}, {DungeonID: 100004531}}}
	if _, e := s.ChargeConquestEntry(ctx, role, "r", admission, now); e != nil {
		t.Fatal(e)
	}
	a, e := s.BeginNightmareAttempt(ctx, role, "r", 100004531, now)
	if e != nil || a != 1 {
		t.Fatal(a, e)
	}
	item, e := s.GrantBagItem(ctx, role, "potion", 2000, 10, 100, "[waste]")
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 8; i++ {
		u := NightmareRecoveryUse{Run: "r", Attempt: a, Receipt: fmt.Sprint(i)}
		if _, e = s.ConsumeStackable(ctx, role, item.Slot, 2000, u); e != nil {
			t.Fatal(e)
		}
		if _, e = s.ConsumeStackable(ctx, role, item.Slot, 2000, u); e == nil {
			t.Fatal("duplicate consumed")
		}
	}
	if _, e = s.ConsumeStackable(ctx, role, item.Slot, 2000, NightmareRecoveryUse{Run: "r", Attempt: a, Receipt: "ninth"}); e == nil {
		t.Fatal("9th recovery consumed")
	}
	n, e := s.NightmareRecoveryCount(ctx, role, NightmareRecoveryUse{Run: "r", Attempt: a})
	if e != nil || n != 8 {
		t.Fatal(n, e)
	}
	a2, e := s.BeginNightmareAttempt(ctx, role, "r", 100004531, now.Add(time.Second))
	if e != nil || a2 != 2 {
		t.Fatal(a2, e)
	}
	if _, e = s.ConsumeStackable(ctx, role, item.Slot, 2000, NightmareRecoveryUse{Run: "r", Attempt: a, Receipt: "old"}); e == nil {
		t.Fatal("stale attempt consumed")
	}
	u := NightmareRecoveryUse{Run: "r", Attempt: a2, Receipt: "fresh"}
	if _, e = s.ConsumeStackable(ctx, role, item.Slot, 2000, u); e != nil {
		t.Fatal(e)
	}
	finish := now.Add(time.Second + 7780*time.Millisecond)
	r, e := s.SettleNightmareKnown(ctx, role, u, rule, 100004531, 1, 7780, -50000, finish)
	if e != nil || r.Time != -778 || r.Recovery != -15000 || r.KnownScore() != 934222 {
		t.Fatal(r, e)
	}
	again, e := s.SettleNightmareKnown(ctx, role, u, rule, 100004531, 1, 7780, -50000, finish)
	if e != nil || again != r {
		t.Fatal(again, e)
	}
	rank, e := s.NightmareKnownScores(ctx, r.Period, 100004531)
	if e != nil || len(rank) != 1 || rank[0] != r {
		t.Fatal(rank, e)
	}
	if e = s.OpenMail(ctx); e != nil {
		t.Fatal(e)
	}
	mail, e := s.PendingCNMail(ctx, role, true)
	if e != nil || len(mail) != 0 {
		t.Fatal(mail, e)
	}
	if _, e = s.ChargeConquestEntry(ctx, role, "unknown", admission, now); e != nil {
		t.Fatal(e)
	}
	a, e = s.BeginNightmareAttempt(ctx, role, "unknown", 100004531, now)
	if e != nil {
		t.Fatal(e)
	}
	u = NightmareRecoveryUse{Run: "unknown", Attempt: a, Unknown: true, Receipt: "unknown-source"}
	if _, e = s.ConsumeStackable(ctx, role, item.Slot, 2000, u); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SettleNightmareKnown(ctx, role, u, rule, 100004531, 1, 1000, 0, now.Add(time.Second)); e != nil {
		t.Fatal(e)
	}
	rank, e = s.NightmareKnownScores(ctx, r.Period, 100004531)
	if e != nil || len(rank) != 1 || rank[0] != r {
		t.Fatal("unknown telemetry entered provisional rank", rank, e)
	}
}
