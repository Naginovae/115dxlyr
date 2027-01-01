package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"encoding/binary"
	"fmt"
)

// Connection-local evidence. Entered scene and movie callback are not
// interchangeable with an arbitrary town C1417. No packets echo C1417.
type story21029State struct {
	owner           *quest.Session
	scene           *tutorial.Session
	movie, returned bool
}

func (r *story21029State) tryStart(d *catalog.Dungeon, qs *quest.Session) (*tutorial.Session, []tutorial.Packet, error) {
	if d == nil || qs == nil || qs.World == nil {
		return nil, nil, nil
	}
	if r.owner != qs || qs.World.Position.Town != 39 || qs.World.Position.Area != 1 {
		*r = story21029State{}
	}
	if r.owner == qs {
		return nil, nil, nil
	}
	pending, e := qs.Story21029Pending()
	if e != nil || !pending {
		return nil, nil, e
	}
	if d.ID != catalog.Story21029Dungeon || d.QuestID != catalog.Story21029Quest || !d.NoFatigue || !d.NoExperience || qs.Role.ID <= 0 || qs.Role.ID >= 65535 || qs.InDungeon {
		return nil, nil, fmt.Errorf("invalid 21029 scene entry")
	}
	scene, e := tutorial.NewQuestDungeon(*d, uint16(qs.Role.ID))
	if e != nil {
		return nil, nil, e
	}
	scene.CinematicOnly = true
	scene.Role = qs.Role.ID
	scene.Store = qs.Store
	scene.Gameplay = qs.Gameplay
	scene.FatigueUsed = qs.Role.FatigueUsed
	scene.FatigueLimit = qs.Role.Fatigue
	packets, e := scene.StartAfterResult()
	if e != nil {
		return nil, nil, e
	}
	*r = story21029State{owner: qs, scene: scene}
	qs.InDungeon = true
	return scene, packets, nil
}
func (r *story21029State) owns(qs *quest.Session, s *tutorial.Session) bool {
	return qs != nil && r.owner == qs && s != nil && r.scene == s && s.Active && s.Loaded && s.CinematicOnly && s.Normal && !s.Raid && !s.PlayerDead() && s.Role == qs.Role.ID && s.Dungeon.ID == catalog.Story21029Dungeon && s.Dungeon.QuestID == catalog.Story21029Quest && s.Room.ID == catalog.Story21029Map
}
func (r *story21029State) observe(qs *quest.Session, s *tutorial.Session, body []byte) bool {
	if !r.owns(qs, s) || len(body) != 16 || binary.LittleEndian.Uint32(body) != catalog.Story21029Movie {
		return false
	}
	for _, v := range body[4:] {
		if v != 0 {
			return false
		}
	}
	r.movie = true
	return true
}
func (r *story21029State) leave(qs *quest.Session, s *tutorial.Session) {
	if r.scene == s && r.owner == qs && s != nil {
		r.returned = r.movie && r.owns(qs, s)
		r.scene = nil
	}
}
func (r *story21029State) confirm(qs *quest.Session, s *tutorial.Session, body []byte) ([]quest.Packet, error) {
	if !r.movie || r.owner != qs || !(r.owns(qs, s) || r.returned && s == nil) {
		return nil, fmt.Errorf("21029 movie end has not been observed in its own scene")
	}
	return qs.ConfirmStory21029(body)
}
