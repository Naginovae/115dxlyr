package characters

import (
	"context"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
)

func TestPrimevalRoadQuestAccountScope(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(s.OpenGameplay(ctx))
	check(s.OpenQuests(ctx))
	create := func(name string) int64 {
		t.Helper()
		c, err := s.Create(ctx, name, 0, make([]byte, 12))
		check(err)
		return c.ID
	}
	first, second, third := create("RoadOne"), create("RoadTwo"), create("RoadThree")
	_, err = s.db.Exec("UPDATE characters SET account='other' WHERE id=?", third)
	check(err)
	source := strings.Repeat("e", 64)
	q := catalog.QuestCatalog{}
	q.Source.Checksum = source
	if s.EnablePrimevalRoadQuests(&q) == nil {
		t.Fatal("activated unverified quest IDs")
	}
	assertEmpty := func(id int64, src string) {
		t.Helper()
		rows, err := s.Quests(ctx, id, src)
		check(err)
		if len(rows) > 0 {
			t.Fatalf("unexpected shared state %v", rows)
		}
	}
	// A server without the event must keep its old local quest semantics,
	// even when using the same numeric ID on another source.
	const inactive = "legacy"
	check(s.AcceptQuest(ctx, first, 26598, inactive, 0))
	level := func(uint64) byte { return 1 }
	_, err = s.FinishQuest(ctx, first, 26598, inactive, catalog.QuestReward{}, level)
	check(err)
	assertEmpty(second, inactive)
	// Isolate storage behavior from the live map/script integration test.
	_, err = s.db.Exec(createRoadCompletions)
	check(err)
	s.roadQuestSource = source
	check(s.AcceptQuest(ctx, second, 26588, source, 0))
	if _, err = s.FinishQuest(ctx, second, 26588, source, catalog.QuestReward{}, level, catalog.QuestMaterial{Template: 1, Amount: 1}); err == nil {
		t.Fatal("missing material consumed a claim")
	}
	late := create("RoadLate")
	assertEmpty(late, source)
	_, err = s.FinishQuest(ctx, second, 26588, source, catalog.QuestReward{}, level)
	check(err)
	check(s.AcceptQuest(ctx, second, 3145, source, 0))
	_, err = s.FinishQuest(ctx, second, 3145, source, catalog.QuestReward{}, level)
	check(err)
	assertEmpty(third, source)
	assertEmpty(late, inactive)
	rows, err := s.Quests(ctx, late, source)
	check(err)
	if len(rows) != 1 || rows[0].ID != 26588 || rows[0].Status != "completed" {
		t.Fatalf("wrong shared records %v", rows)
	}
	if _, err = s.Quests(ctx, first, source); err == nil {
		t.Fatal("ignored stale quest source")
	}
}
