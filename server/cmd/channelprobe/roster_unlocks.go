package main

import (
	"dnflocal/internal/characters"
	"dnflocal/internal/world"
)

// The roster describes per-character quest progress, independently of the
// endpoint selected for login. A level-only rule has no quest flag.
func rosterChannelUnlocks(table *world.ChannelTownTable, quests []characters.QuestState) characters.ChannelUnlocks {
	if table == nil {
		return nil
	}
	completed := make(map[uint32]bool)
	for _, q := range quests {
		if q.Status == "completed" && q.Remaining == 0 {
			completed[uint32(q.ID)] = true
		}
	}
	unlocked := make(characters.ChannelUnlocks)
	for typ, rule := range table.Admissions {
		if rule.UnlockQuest != nil && *rule.UnlockQuest > 0 && *rule.UnlockQuest <= 65535 && completed[uint32(*rule.UnlockQuest)] {
			unlocked[typ] = true
		}
	}
	return unlocked
}
