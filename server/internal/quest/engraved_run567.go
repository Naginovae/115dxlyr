package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

// Admission boundary for a future observed 56.7.15 semi-raid 39 command.
// The selected rotation and run token must be supplied by the server's
// verified admission owner; neither is inferred from a client packet.
func (s *Session) BeginEngravedCandidate567(rules *catalog.EngravedRules567, run string, activeDungeon uint32, npc uint32, now time.Time) error {
	if s == nil || s.Store == nil || s.Catalog == nil || s.World == nil || s.InDungeon || !s.World.Transient || !s.EngravedChannel567 || s.Role.ID <= 0 || s.World.Role.ID != s.Role.ID || s.World.Position.Town != catalog.EngravedTown || s.World.Position.Area != 1 || npc != 100003123 || !s.HasNPC(npc) || !s.Catalog.Quests[catalog.EngravedGuideQuest].EngravedQuest567() || rules == nil || uint32(s.Role.Level) < rules.MinimumLevel {
		return fmt.Errorf("engraved entry requires source village, NPC and owned role")
	}
	return s.Store.BeginEngraved567(context.Background(), s.Role.ID, run, rules, activeDungeon, s.Catalog.Source.Checksum, now)
}
func (s *Session) FinishEngravedCandidate567(rules *catalog.EngravedRules567, run string, dungeon, mapID, monster uint32, now time.Time) (bool, error) {
	if s == nil || s.Store == nil || !s.InDungeon || s.Catalog == nil || !s.Catalog.Quests[catalog.EngravedRewardQuest].EngravedQuest567() {
		return false, fmt.Errorf("engraved battle owner required")
	}
	advance, e := s.Store.FinishEngravedBoss567(context.Background(), s.Role.ID, run, rules, dungeon, mapID, monster, now)
	if advance {
		s.Dirty = true
	}
	return advance, e
}
