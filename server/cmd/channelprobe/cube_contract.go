package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/tutorial"
)

func cubeSceneReady(s *tutorial.Session, role int64) bool {
	return s != nil && s.Role == role && int64(s.Actor) == role && s.Active && s.Loaded && !s.PlayerDead() && !s.Completed && !s.RaidRoomCleared && s.ResultPackets == nil && s.Run != "" && !s.Odyssey && !s.CinematicOnly
}
func cubeFreeMaterials(s *tutorial.Session) bool {
	if s == nil {
		return false
	}
	if s.Dungeon.ID == catalog.DestinyDungeonID || s.Dungeon.ID == catalog.Destiny3DungeonID {
		return true
	}
	v := catalog.SectionTokens(s.Dungeon.Source, "[free skill consume item]")
	return len(v) == 1 && v[0].Type == 0 && v[0].Value == 1
}
