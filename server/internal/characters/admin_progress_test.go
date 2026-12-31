package characters

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func adminProgressSave(t *testing.T, odyssey bool) (*Store, Role, *catalog.Gameplay) {
	t.Helper()
	s, r, _, g := tutorialSave(t, odyssey)
	for _, open := range []func(context.Context) error{s.OpenQuestsAndWallets, s.OpenAdmin} {
		if err := open(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	cells := []pvf.Token{{Type: 3, Text: "[sp table]"}}
	g.ExperienceThresholds = nil
	for i := 1; i <= 115; i++ {
		cells = append(cells, pvf.Token{Value: int32(i)}, pvf.Token{Value: 40})
		if i > 1 {
			g.ExperienceThresholds = append(g.ExperienceThresholds, uint64(i-1)*500)
		}
	}
	g.Rules = map[string]catalog.Script{"etc/sptable.etc": {Cells: cells}}
	return s, r, g
}

func TestAdminProgressLevelAndSharedSP(t *testing.T) {
	ctx := t.Context()
	s, r, g := adminProgressSave(t, false)
	if _, err := s.FinishTutorial(ctx, r.ID, g, Position{Town: 38}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddExperience(ctx, r.ID, "quest-payout", 127, g.Level); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenLearnedSkills(ctx); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO learned_skills VALUES(?,0,8,2,20,'test-source'),(?1,1,9,1,10,'test-source')",
		"INSERT INTO quests VALUES(?,3145,'test-source','accepted',3)",
	} {
		if _, err := s.db.Exec(q, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.AdminProgressRoles(ctx, g)
	if err != nil || len(before) != 1 || !before[0].CanLevel || before[0].SP != 50 || before[0].XP != 627 {
		t.Fatalf("before=%+v err=%v", before, err)
	}
	key := "progress-level-000001"
	first, err := s.AdminProgress(ctx, key, r.ID, "level", 115, g)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.AdminProgress(ctx, key, r.ID, "level", 115, g); err != nil || again != first {
		t.Fatalf("replay %s %v", again, err)
	}
	if _, err := s.AdminProgress(ctx, key, r.ID, "level", 110, g); err == nil {
		t.Fatal("accepted a conflicting replay")
	}
	after, err := s.AdminProgressRoles(ctx, g)
	if err != nil || len(after) != 1 || after[0].CanLevel || after[0].Level != 115 || after[0].XP != 57000 || after[0].SP != 4570 || after[0].TotalSP != 4600 {
		t.Fatalf("after=%+v err=%v", after, err)
	}
	sp, err := s.RemainingSkillPoints(ctx, r.ID, after[0].Level, *g)
	if err != nil || sp[0] != after[0].SP || sp[1] != sp[0] {
		t.Fatalf("game SP %v, err %v", sp, err)
	}
	var n, grant, remaining int
	if err := s.db.QueryRow("SELECT COUNT(*),sum(experience_delta),(SELECT remaining FROM quests WHERE character_id=?) FROM gameplay_events WHERE event_key LIKE 'admin-level:%'", r.ID).Scan(&n, &grant, &remaining); err != nil || n != 1 || grant != 57000-627 || remaining != 3 {
		t.Fatalf("event=%d delta=%d remaining=%d err=%v", n, grant, remaining, err)
	}
	if h, err := s.AdminHistory(ctx); err != nil || len(h) != 1 || h[0].Kind != "progress" || h[0].Result != first {
		t.Fatalf("history=%+v err=%v", h, err)
	}
}

func TestAdminProgressFatigue(t *testing.T) {
	ctx := t.Context()
	s, r, g := adminProgressSave(t, false)
	if _, err := s.db.Exec("UPDATE characters SET fatigue=156,bonus_fatigue=30 WHERE id=?", r.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.SpendFatigue(ctx, r.ID, "room-a", 19); err != nil {
		t.Fatal(err)
	}
	key := "progress-fatigue-0001"
	first, err := s.AdminProgress(ctx, key, r.ID, "fatigue", 0, g)
	if err != nil {
		t.Fatal(err)
	}
	var record struct{ Before, After int }
	if err := json.Unmarshal([]byte(first), &record); err != nil || record.Before != 137 || record.After != 156 {
		t.Fatal(first, err)
	}
	if used, _, charged, err := s.SpendFatigue(ctx, r.ID, "room-a", 19); err != nil || charged || used != 0 {
		t.Fatal(used, charged, err)
	}
	if _, _, _, err := s.SpendFatigue(ctx, r.ID, "room-b", 7); err != nil {
		t.Fatal(err)
	}
	if again, err := s.AdminProgress(ctx, key, r.ID, "fatigue", 0, g); err != nil || again != first {
		t.Fatal(again, err)
	}
	roles, err := s.AdminRoles(ctx)
	if err != nil || len(roles) != 1 || roles[0].Fatigue != 156 || roles[0].FatigueUsed != 7 || roles[0].BonusFatigue != 30 {
		t.Fatal(roles, err)
	}
}

func TestAdminProgressRejectsInvalidState(t *testing.T) {
	for _, scenario := range []string{"pending", "odyssey", "foreign", "deleted", "missing", "downgrade", "range", "mismatch", "audit", "collision", "uninitialized"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			s, r, g := adminProgressSave(t, scenario == "odyssey")
			if scenario != "pending" && scenario != "uninitialized" {
				if _, err := s.FinishTutorial(ctx, r.ID, g, Position{Town: 38}); err != nil {
					t.Fatal(err)
				}
			}
			const key = "bad-progress-key-000001"
			value, id := uint32(100), r.ID
			var query string
			switch scenario {
			case "foreign":
				g.Source.Checksum = "other"
			case "deleted":
				query = "UPDATE characters SET account='deleted:1'"
			case "missing":
				id = 900
			case "downgrade":
				value = 2
			case "range":
				value = 371 // A byte cast would yield 115.
			case "mismatch":
				query = "UPDATE characters SET level=4"
			case "audit":
				query = "CREATE TRIGGER fail_admin BEFORE INSERT ON admin_operations_v114 BEGIN SELECT RAISE(ABORT,'test'); END"
			case "collision":
				query = "INSERT INTO gameplay_events VALUES('admin-level:" + key + "',1,50)"
			case "uninitialized":
				query = "DROP TABLE character_initial_state"
			}
			if query != "" {
				if _, err := s.db.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			before, err := s.TotalExperience(ctx, r.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.AdminProgress(ctx, key, id, "level", value, g); err == nil {
				t.Fatal("unexpectedly leveled")
			}
			if after, err := s.TotalExperience(ctx, r.ID); err != nil || after != before {
				t.Fatalf("before=%d after=%d err=%v", before, after, err)
			}
			if h, err := s.AdminHistory(ctx); err != nil || len(h) != 0 {
				t.Fatalf("history=%+v err=%v", h, err)
			}
		})
	}
}

func TestAdminProgressCNLevelCap(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to verify the local CN level tables")
	}
	meta, err := os.ReadFile(filepath.Join(dir, "source.json"))
	if err != nil {
		t.Fatal(err)
	}
	var source pvf.ArchiveSnapshot
	if err := json.Unmarshal(meta, &source); err != nil {
		t.Fatal(err)
	}
	game, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	s, r, _ := adminProgressSave(t, false)
	ctx := t.Context()
	if _, err := s.db.Exec("UPDATE character_initial_state SET source_sha256=?,state_json=json_set(state_json,'$.source',?1)", source.Checksum); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishTutorial(ctx, r.ID, &game, Position{Town: 38}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AdminProgress(ctx, "test-cn-level-cap-1", r.ID, "level", 115, &game); err != nil {
		t.Fatal(err)
	}
	rows, err := s.AdminProgressRoles(ctx, &game)
	if err != nil || len(rows) != 1 || rows[0].Level != 115 || rows[0].XP != game.ExperienceForLevel(115) || rows[0].SP == 0 {
		t.Fatal(rows, err)
	}
	t.Logf("CN level %d XP %d SP %d", rows[0].Level, rows[0].XP, rows[0].SP)
}
