package main

import (
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/world"
)

func TestRosterChannelUnlocksFromCompletedQuest(t *testing.T) {
	id := 21019
	table := &world.ChannelTownTable{Admissions: map[uint32]world.ChannelTownAdmission{
		82: {UnlockQuest: &id}, 83: {UnlockQuest: &id}, 93: {},
	}}
	for _, q := range []characters.QuestState{
		{ID: 21018, Status: "completed"}, {ID: 21019, Status: "accepted"}, {ID: 21019, Status: "abandoned"}, {ID: 21019, Status: "completed", Remaining: 1},
	} {
		if got := rosterChannelUnlocks(table, []characters.QuestState{q}); len(got) != 0 {
			t.Fatalf("unexpected unlock %+v for %+v", got, q)
		}
	}
	qs := []characters.QuestState{{ID: 21019, Status: "completed"}}
	got := rosterChannelUnlocks(table, qs)
	if len(got) != 2 || !got[82] || !got[83] || len(rosterChannelUnlocks(nil, qs)) != 0 {
		t.Fatalf("wrong flags %+v", got)
	}
	payload, err := characters.ListWithChannelUnlocks([]characters.Role{{ID: 3, Name: "Rider", Level: 115}}, map[int64]characters.ChannelUnlocks{3: got})
	if err != nil || payload[len(payload)-10-93+43] != 1 {
		t.Fatalf("Bakal not enabled: %v", err)
	}
}
