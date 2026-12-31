package quest

import (
	"context"

	"dnflocal/internal/catalog"
)

func (s *Session) atDestiny3Goal(d catalog.QuestDefinition) bool {
	if s.InDungeon || s.World == nil || s.World.Transient {
		return false
	}
	p := s.World.Position
	if d.ID == catalog.Destiny3Intro {
		return d.Destiny3Start(p.Town, p.Area)
	}
	return p.Town == catalog.Destiny3Town && p.Area == 0
}

// ClearDestiny3 is called by the event's final dungeon settlement only.
// A room clear, town arrival and client quest triggers cannot confer credit.
func (s *Session) ClearDestiny3(dungeonID uint32) error {
	d := s.Catalog.Quests[catalog.Destiny3Clear]
	if d.Kind != "[clear a dungeon]" || !objective(d) || uint32(d.ObjectiveCells[0].Value) != dungeonID {
		return nil
	}
	ctx := context.Background()
	src := s.Catalog.Source.Checksum
	qs, err := s.Store.Quests(ctx, s.Role.ID, src)
	if err != nil {
		return err
	}
	for _, q := range qs {
		if q.ID != catalog.Destiny3Clear || q.Status != "accepted" || q.Remaining == 0 {
			continue
		}
		if err := s.Store.ProgressQuest(ctx, s.Role.ID, q.ID, src); err != nil {
			return err
		}
		s.Dirty = true
		break
	}
	return nil
}
