package characters

import (
	"errors"
	"testing"
	"time"
)

func TestLegionResumeAtomicAdmission(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	now := time.Date(2026, 12, 29, 1, 2, 3, 4, time.UTC)
	cp := LegionResume{Role: role, Content: 106, Source: "cn", Run: "a", Week: "2026-12-24", ChannelType: 48,
		Server: 2, Channel: 72, Version: 1, State: []byte("phase 0"), Expires: now.Add(300 * time.Second)}
	rule := LegionAdmission{Content: 106, Week: cp.Week, Limit: 4, Resume: &cp}
	claim := func(want LegionResume, at time.Time, found bool) LegionResume {
		t.Helper()
		got, err := s.ClaimLegionResume(ctx, want.Role, want.Server, want.Channel, want.ChannelType, want.Week, want.Source, at)
		if err != nil || (got.Run != "") != found || found && (got.Run != want.Run || got.Content != want.Content || string(got.State) != string(want.State) || !got.Expires.Equal(want.Expires)) {
			t.Fatalf("claim %+v at %v returned %+v, %v", want, at, got, err)
		}
		return got
	}
	// No record on an older save. Neither an uncommitted attempt nor an
	// old admission is enough to reconstruct an encounter.
	claim(cp, now, false)
	legacy := rule
	legacy.Resume = nil
	if _, err := s.ChargeLegionEntry(ctx, role, "old", 0, nil, legacy); err != nil {
		t.Fatal(err)
	}
	claim(cp, now, false)
	cost := []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 10362432, Name: "test"}}}}
	if _, err := s.ChargeLegionEntry(ctx, role, cp.Run, 8, cost, rule); err == nil {
		t.Fatal("charged without ticket")
	}
	claim(cp, now, false)
	if _, err := s.ChargeLegionEntry(ctx, role, "mismatched", 8, nil, rule); err == nil {
		t.Fatal("substituted another run")
	}
	for i := 0; i < 2; i++ {
		a, err := s.ChargeLegionEntry(ctx, role, cp.Run, 8, nil, rule)
		if err != nil || a.Charged != (i == 0) || a.Used != 8 {
			t.Fatal(a, err)
		}
	}
	for _, modify := range []func(*LegionResume){
		func(r *LegionResume) { r.Role++ }, func(r *LegionResume) { r.Source = "other" }, func(r *LegionResume) { r.Channel++ },
		func(r *LegionResume) { r.Server++ }, func(r *LegionResume) { r.ChannelType++ },
	} {
		wrong := cp
		modify(&wrong)
		claim(wrong, now, false)
	}
	newer := claim(cp, now, true)
	if err := s.SaveLegionResume(ctx, &cp); !errors.Is(err, ErrLegionResumeConflict) {
		t.Fatal("old session overwrote resumed one", err)
	}
	if err := s.FinishLegionResume(ctx, cp); !errors.Is(err, ErrLegionResumeConflict) {
		t.Fatal("old session removed resumed one", err)
	}
	newer.State = []byte("phase 1")
	if err := s.SaveLegionResume(ctx, &newer); err != nil {
		t.Fatal(err)
	}
	cp.Run = "competing"
	if _, err := s.ChargeLegionEntry(ctx, role, cp.Run, 8, nil, rule); !errors.Is(err, ErrLegionResumeConflict) {
		t.Fatal("consumed again", err)
	}
	if n, err := s.LegionEntryCount(ctx, role, 106, cp.Week); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	claim(newer, cp.Expires.Add(-1), true)
	claim(newer, cp.Expires, false)
	claim(newer, now, false)
	if a, err := s.ChargeLegionEntry(ctx, role, cp.Run, 8, nil, rule); err != nil || !a.Charged || a.Used != 16 {
		t.Fatal(a, err)
	}
	if err := s.FinishLegionResume(ctx, cp); err != nil {
		t.Fatal(err)
	}
	claim(cp, now, false)
}

func TestLegionResumeRejectsEndedRuns(t *testing.T) {
	for _, end := range []string{"reward", "quest", "missing receipt", "reset"} {
		t.Run(end, func(t *testing.T) {
			s, role := dungeonEntryStore(t, 156)
			ctx := t.Context()
			now := time.Now()
			cp := LegionResume{Role: role, Content: 107, Source: "cn", Run: "run", Week: "2026-12-24", ChannelType: 91,
				Server: 2, Channel: 72, Version: 1, State: []byte("phase 0"), Expires: now.Add(300 * time.Second)}
			a, err := s.ChargeLegionEntry(ctx, role, cp.Run, 0, nil, LegionAdmission{Week: cp.Week, Limit: 3, Content: cp.Content, Resume: &cp})
			if err != nil || !a.Charged || a.Used != 0 {
				t.Fatal(a, err)
			}
			switch end {
			case "reward":
				ok, err := s.SettleSolo(ctx, role, cp.Run, cp.Content, cp.Week, 1, []MailAttachment{{Template: 10362432, Count: 1, Kind: "material", StackLimit: 100}})
				if err != nil || !ok {
					t.Fatal(err)
				}
			case "quest":
				if _, err = s.RecordLegionQuestClear(ctx, role, cp.Source, cp.Content, 2, cp.Run, nil); err != nil {
					t.Fatal(err)
				}
			case "missing receipt":
				if _, err = s.db.ExecContext(ctx, "DELETE FROM fatigue_events WHERE character_id=?", role); err != nil {
					t.Fatal(err)
				}
			case "reset":
				cp.Week = "2026-12-31"
			}
			got, err := s.ClaimLegionResume(ctx, role, cp.Server, cp.Channel, cp.ChannelType, cp.Week, cp.Source, now)
			if err != nil || got.Run != "" {
				t.Fatal("recovered an ended run", got, err)
			}
			var n int
			if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM legion_resume WHERE character_id=?", role).Scan(&n); err != nil || n != 0 {
				t.Fatal("stale record", n, err)
			}
		})
	}
}
