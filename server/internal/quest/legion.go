package quest

import (
	"context"

	"dnflocal/internal/catalog"
)

// The CN side quests use zero-based content and difficulty indices. Operation
// objectives instead carry the wire content ID and a one-based operation.
type legionObjective struct {
	first, last                  uint16
	minDifficulty, maxDifficulty byte
	required, fame               uint32
}

func legionGoal(d catalog.QuestDefinition) (legionObjective, bool) {
	var goal legionObjective
	c := d.ObjectiveCells
	if d.Grade != "[side]" || len(d.Pending) != 0 || len(c) < 2 {
		return goal, false
	}
	for _, v := range c {
		if v.Type != 0 || v.Value < 0 {
			return goal, false
		}
	}
	fame := cells(d.Script.Cells, "[fame value]")
	if len(fame) != 1 || fame[0].Type != 0 || fame[0].Value < 0 {
		return goal, false
	}
	goal.fame = uint32(fame[0].Value)
	goal.required = uint32(c[len(c)-1].Value)
	if goal.required == 0 {
		return goal, false
	}
	switch d.Kind {
	case "[legion content clear]":
		// Forest normal and hard share a single quest. Other guides list one content.
		if !(len(c) == 2 && c[0].Value <= 5 || len(c) == 3 && c[0].Value == 3 && c[1].Value == 4) {
			return goal, false
		}
		goal.first, goal.last = 101+uint16(c[0].Value), 101+uint16(c[len(c)-2].Value)
		goal.maxDifficulty = 2
	case "[legion content clear with difficulty]":
		// The supported Apocalypse guide lists expert and master before the count.
		if len(c) != 4 || c[0].Value != 6 || c[1].Value != 1 || c[2].Value != 2 {
			return goal, false
		}
		goal.first, goal.last = 107, 107
		goal.minDifficulty, goal.maxDifficulty = byte(c[1].Value), byte(c[2].Value)
	case "[legion operation clear]":
		// ApocalypseSelectedOperation maps local choice 2 to operation 3. Other
		// legions can use card types or monthly proofs, which need different owners.
		if len(c) != 3 || c[0].Value != 107 || c[1].Value != 3 {
			return goal, false
		}
		goal.first, goal.last = 107, 107
		goal.minDifficulty, goal.maxDifficulty = byte(c[1].Value-1), byte(c[1].Value-1)
	default:
		return goal, false
	}
	return goal, true
}

// LegionCleared is called only by final settlement, including a clear after
// the weekly reward cap. No intermediate boss or client command can credit it.
func (s *Session) LegionCleared(content uint16, difficulty byte, run string) (bool, error) {
	ctx := context.Background()
	src := s.Catalog.Source.Checksum
	qs, err := s.Store.Quests(ctx, s.Role.ID, src)
	if err != nil {
		return false, err
	}
	var matched []uint16
	for _, q := range qs {
		if q.Status != "accepted" || q.Remaining == 0 {
			continue
		}
		goal, ok := legionGoal(s.Catalog.Quests[uint32(q.ID)])
		if ok && goal.first <= content && content <= goal.last && goal.minDifficulty <= difficulty && difficulty <= goal.maxDifficulty {
			matched = append(matched, q.ID)
		}
	}
	changed, err := s.Store.RecordLegionQuestClear(ctx, s.Role.ID, src, content, difficulty, run, matched)
	if changed {
		s.Dirty = true
	}
	return changed, err
}
