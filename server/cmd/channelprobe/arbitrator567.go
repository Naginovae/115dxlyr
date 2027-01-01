package main

import (
	"dnflocal/internal/characters"
	"dnflocal/internal/world"
)

func arbGate567(s *world.Session) bool {
	if s == nil || s.Transient {
		return false
	}
	p := s.Position
	return p.Town == 174 && p.Area == 1 || p.Town == 78 && p.Area == 0
}
func arbQuest567(qs []characters.QuestState, town uint32) bool {
	var a, b bool
	for _, q := range qs {
		if q.Status == "completed" {
			a = a || q.ID == 21237
			b = b || q.ID == 21115
		}
	}
	return a && (town != 174 || b)
}
