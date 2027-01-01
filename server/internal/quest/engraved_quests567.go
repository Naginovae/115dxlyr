package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"fmt"
)

func (s *Session) checkEngravedQuest567(op uint16, d catalog.QuestDefinition) error {
	if op == 32 {
		return fmt.Errorf("engraved side quests cannot be abandoned")
	}
	if op == 31 && s.Role.Fame < catalog.EngravedQuestFame {
		return fmt.Errorf("engraved quest requires fame119414")
	}
	if op == 33 && d.ID == catalog.EngravedRewardQuest {
		return nil
	} // actual kill receipt is still required in Handle
	if s.World == nil || s.InDungeon || (s.World.Transient && !s.EngravedChannel567) || s.World.Role.ID != s.Role.ID || s.World.Position.Town != catalog.EngravedTown || s.World.Position.Area != 1 {
		return fmt.Errorf("engraved quest requires source village")
	}
	if op == 31 && !s.HasNPC(100003123) {
		return fmt.Errorf("engraved quest source NPC unavailable")
	}
	return nil
}

// Call solely from the authentic 2026 engraved semi-raid's successful kill
// settlement, never from a client command or the older conquest32. Wrong boss,
// map, dungeon or an unaccepted quest cannot advance the objective.
func (s *Session) SettleEngravedKill567(dungeon, mapID, monster uint32) (bool, error) {
	if s == nil || s.Catalog == nil || s.Store == nil || !s.InDungeon || !s.Catalog.Quests[catalog.EngravedRewardQuest].EngravedQuest567() || dungeon != catalog.EngravedBossDungeon || mapID != catalog.EngravedBossMap || monster != catalog.EngravedBoss {
		return false, nil
	}
	states, e := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if e != nil {
		return false, e
	}
	pre, active := false, false
	for _, q := range states {
		if q.ID == catalog.EngravedGuideQuest && q.Status == "completed" {
			pre = true
		}
		if q.ID == catalog.EngravedRewardQuest && q.Status == "accepted" && q.Remaining == 1 {
			active = true
		}
	}
	if !pre || !active {
		return false, nil
	}
	if e = s.Store.ProgressQuest(context.Background(), s.Role.ID, catalog.EngravedRewardQuest, s.Catalog.Source.Checksum); e != nil {
		return false, e
	}
	s.Dirty = true
	return true, nil
}
