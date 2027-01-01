package tutorial

import (
	"dnflocal/internal/catalog"
	"encoding/binary"
)

// C1417 has no class-1 reply. Only the actual active loaded room's movie is
// recorded; final actor retirement and the final movie together own progress.
func (s *Session) ObserveEpilogueMovie567(body []byte) (bool, error) {
	if s == nil || s.Dungeon.ID != catalog.EpilogueDungeon567 || s.Dungeon.QuestID != catalog.EpilogueQuest567 || !s.CinematicOnly || !s.Active || !s.Loaded || s.PlayerDead() || len(body) != 16 || binary.LittleEndian.Uint32(body) != catalog.EpilogueMovie567(s.Room.ID) {
		return false, nil
	}
	for _, b := range body[4:] {
		if b != 0 {
			return false, nil
		}
	}
	if s.EpilogueMovies567 == nil {
		s.EpilogueMovies567 = map[uint32]bool{}
	}
	s.EpilogueMovies567[s.Room.ID] = true
	_, e := s.completeBoss()
	return true, e
}
