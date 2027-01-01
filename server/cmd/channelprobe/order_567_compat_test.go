package main

import (
	"bytes"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
)

func TestOrderBoundary567Compatibility(t *testing.T) {
	_, _, ds := orderCatalogFixture(t)
	for _, d := range ds.Dungeons {
		if d.ID != 100005014 && d.ID != 100005067 && d.ID != 100005068 {
			continue
		}
		s, err := tutorial.NewQuestDungeon(d, 1)
		if err != nil {
			t.Fatal(err)
		}
		// Verify packet sequencing independently of admission/payment. The
		// real admission and settlement are covered by TestOrderResultCheckpoint.
		s.Normal = false
		s.Order = &catalog.OrderLootRoll{PrimerGrade: 44, OathGrade: 44, RewardBoostIndex: 3}
		entry, err := s.Start()
		if err != nil {
			t.Fatal(err)
		}
		if d.ID == 100005014 {
			if len(entry) != 2 || entry[0].ID != 28 || entry[1].ID != 29 {
				t.Fatalf("ordinary abyss entry %+v", entry)
			}
			orderReplies(t, s, 37, make([]byte, 16), 37, 3, 2830, 2831, 2832, 30)
			orderReplies(t, s, 37, make([]byte, 16), 37, 3, 2830, 2831, 2832, 30)
		} else {
			if len(entry) != 3 || entry[0].ID != 28 || entry[1].ID != 2853 || entry[2].ID != 29 || !bytes.Equal(entry[1].Body, gamewire.OrderBoundaryReward(44, 44, 3)) {
				t.Fatalf("boundary entry %+v", entry)
			}
			orderReplies(t, s, 37, make([]byte, 16), 37, 3, 30)
			// Loading retries must not reintroduce legacy notifications.
			orderReplies(t, s, 37, make([]byte, 16), 37, 3, 30)
		}
	}
}
