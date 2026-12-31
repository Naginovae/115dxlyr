package characters

import (
	"bytes"
	"dnflocal/internal/catalog"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func storyFixture(t *testing.T, odyssey bool) (*Store, Role, *catalog.Starter, *catalog.QuestCatalog) {
	t.Helper()
	s, r, starter, g := tutorialSave(t, odyssey)
	ctx := t.Context()
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	starter.Professions[0].Job = "[swordman]"
	qc := &catalog.QuestCatalog{Source: starter.Source, Quests: map[uint32]catalog.QuestDefinition{
		1: {ID: 1, Grade: "[epic]", MinimumLevel: 2, MaximumLevel: 115, ExposedByNPC: -1},
		2: {ID: 2, Grade: "[epic]", MinimumLevel: 2, MaximumLevel: 115, ExposedByNPC: -1, PrerequisiteGroups: [][]uint32{{1}}},
		3: {ID: 3, Grade: "[side]", MinimumLevel: 2, MaximumLevel: 115, ExposedByNPC: -1},
		4: {ID: 4, Grade: "[epic]", MinimumLevel: 3, MaximumLevel: 115, ExposedByNPC: -1, PrerequisiteGroups: [][]uint32{{2}}},
	}}
	if _, err := s.FinishTutorial(ctx, r.ID, g, Position{Town: 38}); err != nil {
		t.Fatal(err)
	}
	if odyssey {
		if _, err := s.db.Exec("UPDATE characters SET level=2 WHERE id=?", r.ID); err != nil {
			t.Fatal(err)
		}
	}
	return s, r, &starter, qc
}

func TestMainStoryPreviewApplyAndRetry(t *testing.T) {
	s, r, c, q := storyFixture(t, false)
	ctx := t.Context()
	source := q.Source.Checksum
	for _, id := range []uint16{1, 3} {
		if err := s.AcceptQuest(ctx, r.ID, id, source, 1); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.PreviewMainStory(ctx, r.ID, c, q)
	if err != nil || !slices.Equal(ids, []uint16{1, 2}) {
		t.Fatal(ids, err)
	}
	before, err := s.Quests(ctx, r.ID, source)
	if err != nil || len(before) != 2 || before[0].Status != "accepted" {
		t.Fatal(before, err)
	}
	applied, err := s.SkipMainStory(ctx, r.ID, c, q)
	if err != nil || !slices.Equal(ids, applied) {
		t.Fatal(applied, err)
	}
	again, err := s.SkipMainStory(ctx, r.ID, c, q)
	if err != nil || len(again) > 0 {
		t.Fatal(again, err)
	}
	rows, err := s.Quests(ctx, r.ID, source)
	if err != nil || len(rows) != 3 || rows[0].Status != "completed" || rows[0].Remaining != 0 || rows[1].Status != "completed" || rows[2] != before[1] {
		t.Fatal(rows, err)
	}
	if err := s.AcceptQuest(ctx, r.ID, 2, source, 1); err == nil {
		t.Fatal("accepted a skipped quest again")
	}
	receipt, err := s.FinishQuest(ctx, r.ID, 1, source, catalog.QuestReward{Gold: 500, Experience: 100}, nil, catalog.QuestMaterial{Template: 700, Amount: 1})
	if err != nil || receipt.Applied || receipt.Quest != 1 || receipt.Gold != 0 || receipt.Experience != 0 || receipt.Total != 500 || receipt.Level != 2 || len(receipt.Items) != 0 {
		t.Fatal(receipt, err)
	}
}

func TestMainStoryAtomicReject(t *testing.T) {
	for _, scenario := range []string{"odyssey", "missing", "incomplete", "foreign", "receipt"} {
		t.Run(scenario, func(t *testing.T) {
			s, r, c, q := storyFixture(t, scenario == "odyssey")
			ctx := t.Context()
			role := r.ID
			var stmt string
			switch scenario {
			case "missing":
				role = 8001
			case "incomplete":
				stmt = "UPDATE tutorial_progress SET complete=0"
			case "foreign":
				stmt = "INSERT INTO quests VALUES(1,1,'other','accepted',1)"
			case "receipt":
				stmt = "INSERT INTO quest_receipts VALUES(1,2,'test-source','{}')"
			}
			if stmt != "" {
				if _, err := s.db.Exec(stmt); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.SkipMainStory(ctx, role, c, q); err == nil {
				t.Fatal("invalid skip accepted")
			}
			var n int
			if err := s.db.QueryRow("SELECT (SELECT count(*) FROM quests WHERE status='completed')+(SELECT count(*) FROM quest_receipts WHERE quest_id=1)").Scan(&n); err != nil || n != 0 {
				t.Fatalf("partial writes %d %v", n, err)
			}
		})
	}
}

// This is an optional isolated snapshot test. Never open the supplied source
// as a writable database; use a checkpointed copy in the test directory.
func TestMainStoryCNCheckpoint(t *testing.T) {
	dir, save := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_MAIN_STORY_SAVE")
	if dir == "" || save == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR and DNF_TEST_MAIN_STORY_SAVE for the CN 115 snapshot")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	original, err := os.ReadFile(save)
	check(err)
	copied := filepath.Join(t.TempDir(), "copy.sqlite")
	check(os.WriteFile(copied, original, 0600))
	s, err := Open(copied)
	check(err)
	defer s.Close()
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	c, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), q.Source.Checksum)
	check(err)
	var role int64
	check(s.db.QueryRow("SELECT id FROM characters WHERE level=115 AND profession=11 AND account NOT LIKE 'deleted:%' ORDER BY id LIMIT 1").Scan(&role))
	snapshot := func() string {
		var result string
		check(s.db.QueryRow(`SELECT json_array(
			(SELECT group_concat(quote(receipt)) FROM quest_receipts WHERE instr(receipt,'main_story_skip')=0),
			(SELECT group_concat(quote(state_json)) FROM character_initial_state),
			(SELECT group_concat(gold||':'||cera) FROM wallets),
			(SELECT group_concat(balance) FROM account_cera_v109),
			(SELECT group_concat(template||':'||quantity) FROM stackable_items),
			(SELECT group_concat(template||':'||slot) FROM items),
			(SELECT group_concat(level||':'||fatigue_used) FROM characters),
			(SELECT group_concat(total) FROM experience),
			(SELECT group_concat(quest_id||':'||status) FROM quests WHERE character_id<>?))`, role).Scan(&result))
		return result
	}
	before := snapshot()
	prev, err := s.Quests(ctx, role, q.Source.Checksum)
	check(err)
	preview, err := s.PreviewMainStory(ctx, role, &c, &q)
	check(err)
	ids, err := s.SkipMainStory(ctx, role, &c, &q)
	check(err)
	if !slices.Equal(ids, preview) || len(ids) < 800 {
		t.Fatalf("planned=%d applied=%d", len(preview), len(ids))
	}
	for _, id := range []uint16{3149, 3869, 3872, 13763, 21019, 21046, 22988} {
		if !slices.Contains(ids, id) {
			t.Errorf("missing reachable epic %d", id)
		}
	}
	for _, id := range []uint16{3145, 3868, 3870, 3874, 4740, 21020, 21031, 21090, 21657, 22991, 22994} {
		if slices.Contains(ids, id) {
			t.Errorf("wrong branch, prior completion or side quest %d", id)
		}
	}
	if after := snapshot(); after != before {
		t.Fatal("changed previous receipts, inventory, character progression or other roles")
	}
	again, err := s.SkipMainStory(ctx, role, &c, &q)
	check(err)
	if len(again) != 0 {
		t.Fatalf("replayed %d quests", len(again))
	}
	next, err := s.Quests(ctx, role, q.Source.Checksum)
	check(err)
	status := map[uint32]string{}
	for _, x := range next {
		status[uint32(x.ID)] = x.Status
	}
	if more := catalog.MainStoryAvailable(&q, 115, "[at swordman]", 1, status); len(more) > 0 {
		t.Fatalf("unexpected epic quests %v", more)
	}
	unchanged, err := os.ReadFile(save)
	check(err)
	if !bytes.Equal(unchanged, original) {
		t.Fatal("source snapshot changed")
	}
	t.Logf("CN role=%d, prior rows=%d, newly completed=%d, saved rows=%d, Bakal 21019=%s, repeated=%d", role, len(prev), len(ids), len(next), status[21019], len(again))
}
