package quest

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"slices"
	"testing"
)

func TestMainStoryManualAcceptAndNextQuest(t *testing.T) {
	s, store, src := gateSession(t)
	ctx := t.Context()
	first := s.Catalog.Quests[30001]
	first.Grade = "[epic]"
	next := first
	next.ID = 30002
	next.PrerequisiteGroups = [][]uint32{{30001}}
	side := first
	side.ID = 30003
	side.Grade = "[side]"
	s.Catalog.Quests = map[uint32]catalog.QuestDefinition{first.ID: first, next.ID: next, side.ID: side}
	if _, _, err := store.AddExperience(ctx, s.Role.ID, "tutorial-xp", 100, s.Gameplay.Level); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkTutorialComplete(ctx, s.Role.ID, src); err != nil {
		t.Fatal(err)
	}
	s.Role.Level = 2
	if ids := s.Available(nil); !slices.Equal(ids, []uint32{30001, 30003}) {
		t.Fatal(ids)
	}
	for _, want := range []string{"quest_accepted", "quest_accept_retry"} {
		reply, err := s.Handle(31, gatePacket(30001))
		if err != nil || len(reply) == 0 || reply[0].Name != want {
			t.Fatal(err, reply)
		}
	}
	if _, err := s.Handle(31, gatePacket(30002)); err == nil {
		t.Fatal("accepted epic without completing predecessor")
	}
	if ids := s.Available([]characters.QuestState{{ID: 30001, Status: "completed"}}); !slices.Equal(ids, []uint32{30002, 30003}) {
		t.Fatal(ids)
	}
	if ids, err := store.SkipMainStory(ctx, s.Role.ID, s.Starter, s.Catalog); err != nil || !slices.Equal(ids, []uint16{30001, 30002}) {
		t.Fatal(ids, err)
	}
	states, err := store.Quests(ctx, s.Role.ID, src)
	if err != nil {
		t.Fatal(err)
	}
	if ids := s.Available(states); !slices.Equal(ids, []uint32{30003}) {
		t.Fatal(ids)
	}
}
