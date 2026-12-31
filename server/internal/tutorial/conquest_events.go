package tutorial

// AddConquestCoins extends the current encounter budget for a consumed
// Temple support or a Moon Lake gate. Preserve deaths and coins already used.
func (s *Session) AddConquestCoins(delta int) bool {
	if s == nil || !s.Raid || !s.Active || !s.Loaded || s.legion == nil || s.PlayerDead() || delta <= 0 || delta > 65535-s.legion.limit {
		return false
	}
	s.legion.limit += delta
	return true
}
