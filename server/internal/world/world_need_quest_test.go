package world

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"strings"
	"testing"
)

func TestWorldNeedQuestRequiresMatchingCompletion(t *testing.T) {
	ctx := context.Background()
	s, store := selfAreaTestSession(t, 500, 250)
	defer store.Close()
	if err := store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	const quest = 3145
	source := strings.Repeat("a", 64)
	s.Catalog.Source = pvf.ArchiveSnapshot{Format: pvf.FormatScriptCache, Checksum: source}
	key := catalog.AreaKey(38, 0)
	a := s.Catalog.Areas[key]
	a.Pending = []string{"unsupported permission [need quest]", "unsupported permission [/need quest]"}
	a.Definition = []pvf.Token{
		{Type: 3, Text: "[permission]"}, {Type: 3, Text: "[need quest]"},
		{Value: quest}, {Type: 3, Text: "[/need quest]"}, {Type: 3, Text: "[/permission]"},
	}
	a.Portals = []catalog.Portal{{Town: 38, Area: 1, Bounds: [4]int32{10, 10, 20, 20}}}
	s.Catalog.Areas[key] = a
	origin := characters.Position{Town: 38, Area: 1}
	landing := characters.Position{Town: 38, Area: 0, X: 15, Y: 15}
	denied := func(reason string) {
		t.Helper()
		if s.Validate(s.Position) == nil || s.validateTransition(origin, landing) == nil {
			t.Fatalf("allowed movement or reciprocal landing with %s", reason)
		}
	}
	denied("missing quest")
	if err := store.AcceptQuest(ctx, s.Role.ID, quest, source, 0); err != nil {
		t.Fatal(err)
	}
	denied("accepted but unclaimed quest")
	if _, err := store.FinishQuest(ctx, s.Role.ID, quest, source, catalog.QuestReward{}, func(uint64) byte { return 1 }); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(s.Position); err != nil {
		t.Fatal(err)
	}
	if err := s.validateTransition(origin, landing); err != nil {
		t.Fatal(err)
	}
	if s.Validate(landing) == nil {
		t.Fatal("ordinary move outside walkable area accepted")
	}
	s.Store = nil
	denied("missing store")
	s.Store = store
	s.Role.ID++
	denied("other character's completion")
	s.Role.ID--
	s.Catalog.Source.Checksum = strings.Repeat("b", 64)
	denied("other source's completion")
	s.Catalog.Source.Checksum = source
	s.Role.Level = 0
	denied("insufficient level")
	s.Role.Level = 1
	a.Pending = append(a.Pending, "unsupported permission [legend area show gate rate]")
	s.Catalog.Areas[key] = a
	denied("unknown additional condition")
}
