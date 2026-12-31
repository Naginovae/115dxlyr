package characters

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func destiny3QuestCatalog(source string) *catalog.QuestCatalog {
	q := &catalog.QuestCatalog{Quests: make(map[uint32]catalog.QuestDefinition)}
	q.Source.Checksum = source
	for id := uint32(26585); id <= 26587; id++ {
		q.Quests[id] = catalog.QuestDefinition{
			ID: id, IsEvent: true,
			Script: catalog.Script{
				Path: fmt.Sprintf("live/event/chn/2026/1021_decisionsuntodestiny3/quest/decisionsuntodestiny3_%d.qst", id-26584),
				Cells: []pvf.Token{
					{Type: 3, Text: "[show quest on event]"}, {Value: 4171},
					{Type: 3, Text: "[synchronization account quest]"}, {Value: 1},
				},
			},
		}
	}
	return q
}

func TestDestiny3QuestActivation(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	source := strings.Repeat("d", 64)
	partial := destiny3QuestCatalog(source)
	delete(partial.Quests, 26587)
	legacy := destiny3QuestCatalog(source)
	legacy.Quests[26586] = catalog.QuestDefinition{ID: 26586, IsEvent: true}
	for _, q := range []*catalog.QuestCatalog{nil, destiny3QuestCatalog(""), partial, legacy} {
		if s.EnableDestiny3Quests(q) == nil || s.destiny3QuestSource != "" {
			t.Fatal("enabled unverified account quests")
		}
	}
	if err := s.EnableDestiny3Quests(destiny3QuestCatalog(source)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint16{26584, 26585, 26586, 26587, 26588, 26589, 26598} {
		active := s.accountQuestEvents(source).name(id) != ""
		if active != (id >= 26585 && id <= 26587) || s.accountQuestEvents("other").name(id) != "" {
			t.Fatalf("wrong sharing scope for quest %d", id)
		}
	}
}

func TestDestiny3QuestAccountScope(t *testing.T) {
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(":memory:")
	check(err)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	check(s.OpenQuests(ctx))
	create := func(name string) int64 {
		t.Helper()
		c, err := s.Create(ctx, name, 0, make([]byte, 12))
		check(err)
		return c.ID
	}
	first, second, other := create("DestOne"), create("DestTwo"), create("DestOther")
	_, err = s.db.Exec("UPDATE characters SET account='other' WHERE id=?", other)
	check(err)
	source := strings.Repeat("d", 64)
	completed := func(role int64, src string, ids ...uint16) {
		t.Helper()
		got, err := s.Quests(ctx, role, src)
		check(err)
		var want []QuestState
		for _, id := range ids {
			want = append(want, QuestState{ID: id, Status: "completed"})
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v for role %d, want %v", got, role, want)
		}
	}
	level := func(uint64) byte { return 1 }
	reward := catalog.QuestReward{Gold: 50}
	check(s.EnableDestiny3Quests(destiny3QuestCatalog(source)))
	check(s.AcceptQuest(ctx, first, 26585, source, 1))
	completed(second, source)
	check(s.ProgressQuest(ctx, first, 26585, source))
	completed(second, source)
	check(s.AcceptQuest(ctx, second, 26585, source, 0))
	if _, err = s.FinishQuest(ctx, first, 26585, source, reward, level, catalog.QuestMaterial{Template: 1, Amount: 1}); err == nil {
		t.Fatal("completed without required material")
	}
	late := create("DestLate")
	completed(late, source)
	_, err = s.FinishQuest(ctx, first, 26585, source, reward, level)
	check(err)
	completed(second, source, 26585)
	if _, err = s.FinishQuest(ctx, second, 26585, source, reward, level); err == nil || !strings.Contains(err.Error(), "神之试炼") {
		t.Fatalf("duplicate claim result: %v", err)
	}
	gold, err := s.Gold(ctx, second)
	check(err)
	if gold != 0 || s.AcceptQuest(ctx, late, 26585, source, 0) == nil {
		t.Fatal("shared reward or allowed a second acceptance")
	}
	// Existing Primeval Road saves and both enabled events share one table.
	s.roadQuestSource = source
	for _, id := range []uint16{26586, 26587, 26588, 26584} {
		check(s.AcceptQuest(ctx, second, id, source, 0))
		_, err = s.FinishQuest(ctx, second, id, source, reward, level)
		check(err)
	}
	completed(other, source)
	completed(late, "other")
	completed(late, source, 26585, 26586, 26587, 26588)
	s.destiny3QuestSource = ""
	completed(late, source, 26588)
	s.roadQuestSource = ""
	completed(late, source)
	check(s.EnableDestiny3Quests(destiny3QuestCatalog(source)))
	completed(late, source, 26585, 26586, 26587)
}
