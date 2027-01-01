package world

import (
	"dnflocal/internal/gamewire"
	"time"
)

// Stage60 real C42 returned to 221/1, then C36 immediately confirmed
// that same area via flag5 (not the flag0 general same-area arrival).
// The lease exists only in the current connection's transient world session.
type nightmareArrival567 struct {
	owner      int64
	town, area uint32
	until      time.Time
}

func (s *Session) ArmNightmareArrival567(owner int64) {
	if s.Transient && owner > 0 && s.Role.ID == owner && s.Position.Town == 221 && s.Position.Area == 1 {
		s.nightmareArrival = nightmareArrival567{owner: owner, town: s.Position.Town, area: s.Position.Area, until: time.Now().Add(3 * time.Second)}
	}
}

func (s *Session) consumeNightmareArrival567(r gamewire.AreaChange) bool {
	a := s.nightmareArrival
	if a.owner == 0 {
		return false
	}
	// Consume on the first C36 reaching this branch. A stale, unrelated or
	// invalid destination can never preserve the lease for another move.
	s.nightmareArrival = nightmareArrival567{}
	return s.Transient && a.owner == s.Role.ID && time.Now().Before(a.until) &&
		s.Position.Town == a.town && s.Position.Area == a.area &&
		r.Town == a.town && r.Area == a.area &&
		r.PreviousTown == a.town && uint32(r.PreviousArea) == a.area &&
		r.Flag == 5 && r.Extra == 0 && r.Tail == [2]byte{}
}
