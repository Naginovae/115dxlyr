package main

import (
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
)

// NPC 1000 is the sourced ordinary dungeon completion repair/disjoint NPC.
// Allow only its real owned bag route after the normal room has been cleared;
// no arbitrary town NPC or disassembly during an active battle.
func delilahDisjointAllowed567(s *tutorial.Session, role int64, req gamewire.DisjointRequest) bool {
	return s != nil && role > 0 && s.Role == role && s.Active && s.Loaded && s.Completed && s.Normal && !s.Training && !s.Raid && !s.Odyssey && !s.CinematicOnly && !s.PlayerDead() && req.Context == 1000 && req.ToolSpace == 0 && req.ToolSlot == 0xffff
}
