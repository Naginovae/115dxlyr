package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"testing"
)

func tutorialSave(t *testing.T, odyssey bool) (*Store, Role, catalog.Starter, *catalog.Gameplay) {
	t.Helper()
	ctx := t.Context()
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.OpenWorld(ctx); err != nil {
		t.Fatal(err)
	}
	options := make([]byte, 12)
	if odyssey {
		options[creationModeIndex] = odysseyDialogMode
	}
	r, err := store.Create(ctx, "Intro", 0, options)
	if err != nil {
		t.Fatal(err)
	}
	starter := catalog.Starter{Source: pvf.ArchiveSnapshot{Checksum: "test-source"}, Professions: []catalog.Profession{{ID: 0}}}
	if _, err = store.EnsureInitial(ctx, r, starter); err != nil {
		t.Fatal(err)
	}
	return store, r, starter, &catalog.Gameplay{Source: starter.Source, ExperienceThresholds: []uint64{500, 1500}}
}

func TestTutorialLegacySaveRestoresOnlyMissingExperience(t *testing.T) {
	ctx := t.Context()
	store, role, starter, g := tutorialSave(t, false)
	source := starter.Source.Checksum
	if _, err := store.RestoreTutorialExperience(ctx, role.ID, g); err == nil {
		t.Fatal("pending character was eligible for repair")
	}
	// Old scripted saves could have a complete birth stage but no room row.
	if _, err := store.db.ExecContext(ctx, "UPDATE character_initial_state SET state_json=json_set(state_json,'$.birth_stage','complete') WHERE character_id=?", role.ID); err != nil {
		t.Fatal(err)
	}
	saved := Position{Town: 38, Area: 1, X: 544, Y: 311}
	if err := store.SavePosition(ctx, role.ID, source, saved); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddExperience(ctx, role.ID, "prior", 125, g.Level); err != nil {
		t.Fatal(err)
	}
	for _, grant := range []uint64{375, 0} {
		res, err := store.RestoreTutorialExperience(ctx, role.ID, g)
		if err != nil || res.Granted != grant || res.Total != 500 || res.Level != 2 {
			t.Fatalf("restore %+v, want grant %d, err=%v", res, grant, err)
		}
	}
	if ok, err := store.TutorialCompleted(ctx, role.ID, source); err != nil || !ok {
		t.Fatalf("missing quest completion fact: %v", err)
	}
	if _, err := store.FinishTutorial(ctx, role.ID, g, Position{Town: 1}); err != nil {
		t.Fatal(err)
	}
	if pos, err := store.LoadPosition(ctx, role.ID, source, Position{}); err != nil || pos.Town != saved.Town || pos.Area != saved.Area || pos.X != saved.X || pos.Y != saved.Y {
		t.Fatalf("replay changed landing to %+v, err=%v", pos, err)
	}
	var count, amount int
	if err := store.db.QueryRow("SELECT COUNT(*),SUM(experience_delta) FROM gameplay_events WHERE event_key LIKE 'tutorial-level:%'").Scan(&count, &amount); err != nil || count != 1 || amount != 375 {
		t.Fatalf("event count=%d amount=%d err=%v", count, amount, err)
	}
}

func TestTutorialCompletionRejectsMismatchedDataAtomically(t *testing.T) {
	for _, scenario := range []string{"different room source", "different town source", "invalid threshold", "event write failed"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			store, role, starter, g := tutorialSave(t, false)
			source := starter.Source.Checksum
			switch scenario {
			case "different town source":
				if err := store.SavePosition(ctx, role.ID, "other", Position{Town: 4}); err != nil {
					t.Fatal(err)
				}
			case "different room source":
				if err := store.SaveTutorialRoom(ctx, role.ID, "other", 123); err != nil {
					t.Fatal(err)
				}
			case "invalid threshold":
				g.ExperienceThresholds = nil
			case "event write failed":
				if _, err := store.db.Exec("CREATE TRIGGER fail_event BEFORE INSERT ON gameplay_events BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := store.FinishTutorial(ctx, role.ID, g, Position{Town: 38}); err == nil {
				t.Fatal("faulty settlement succeeded")
			}
			state, err := store.EnsureInitial(ctx, role, starter)
			if err != nil || state.BirthStage != "pending" {
				t.Fatalf("stage=%s err=%v", state.BirthStage, err)
			}
			if done, err := store.TutorialCompleted(ctx, role.ID, source); err != nil || done {
				t.Fatalf("progress after failure=%v err=%v", done, err)
			}
			var rows int
			if err := store.db.QueryRow("SELECT (SELECT COUNT(*) FROM world_positions WHERE source=?)+(SELECT COUNT(*) FROM experience)", source).Scan(&rows); err != nil || rows != 0 {
				t.Fatalf("partial settlement: %d rows, err=%v", rows, err)
			}
		})
	}
}

func TestTutorialPreservesHigherLevelsAndOdyssey(t *testing.T) {
	for _, odyssey := range []bool{false, true} {
		store, role, _, g := tutorialSave(t, odyssey)
		var xp uint64
		if !odyssey {
			xp = 1800
			if _, _, err := store.AddExperience(t.Context(), role.ID, "combat", xp, g.Level); err != nil {
				t.Fatal(err)
			}
		}
		res, err := store.FinishTutorial(t.Context(), role.ID, g, Position{Town: 38})
		if err != nil || res.Granted != 0 || res.Total != xp || res.Level != g.Level(xp) {
			t.Fatalf("odyssey=%v result=%+v err=%v", odyssey, res, err)
		}
	}
}
