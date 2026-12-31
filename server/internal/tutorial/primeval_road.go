package tutorial

// [primeval drop object], validated against the origin maps by the importer.
const primevalDropObject uint32 = 407005740

// Each origin maze offers twelve possible destinations but a single round
// trip. The first valid transition fixes this run's branch. Neither the
// sandbag nor its destruction is a dungeon clear condition.
func (s *Session) canMovePrimevalRoad(to [2]byte) bool {
	d := s.Dungeon
	if s.Completed || s.Order == nil || d.MazeIndex < 3 ||
		!s.PrimevalRoad.Dungeon.AllowsMove(d.MazeIndex, [2]byte{s.Room.X, s.Room.Y}, to) {
		return false
	}
	if s.Room.ID != d.ClearMap {
		return s.Room.ID == s.originBranch && to == d.Start
	}
	if s.originBranch != 0 || to == d.Start {
		return false
	}
	// The map importer verifies the trigger-1 wave, followed by just
	// two trigger-2 actors (the crack and the drop object).
	wave := false
	for _, m := range s.Room.Monsters {
		if m.Template == s.Order.Boss || m.Template == primevalDropObject {
			continue
		}
		if !s.Dead[uint16(4096+m.Row)] {
			return false
		}
		wave = true
	}
	return wave
}
