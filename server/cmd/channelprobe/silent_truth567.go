package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"encoding/binary"
	"fmt"
)

type silentTruthState567 struct {
	owner           *quest.Session
	scene           *tutorial.Session
	movie, returned bool
}

func (r *silentTruthState567) tryStart(d *catalog.Dungeon, qs *quest.Session) (*tutorial.Session, []tutorial.Packet, error) {
	if d == nil || qs == nil || qs.World == nil {
		return nil, nil, nil
	}
	if r.owner != qs || qs.World.Position.Town != 252 || qs.World.Position.Area != 0 {
		*r = silentTruthState567{}
	}
	if r.owner == qs {
		return nil, nil, nil
	}
	pending, e := qs.SilentTruthPending567()
	if e != nil || !pending {
		return nil, nil, e
	}
	if d.ID != catalog.SilentTruthDungeon567 || d.QuestID != catalog.SilentTruthQuest567 || !d.NoFatigue || !d.NoExperience || qs.Role.ID <= 0 || qs.Role.ID >= 65535 || qs.InDungeon {
		return nil, nil, fmt.Errorf("silent truth entry mismatch")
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
	pk, e := scene.StartAfterResult()
	if e != nil {
		return nil, nil, e
	}
	*r = silentTruthState567{owner: qs, scene: scene}
	qs.InDungeon = true
	return scene, pk, nil
}
func (r *silentTruthState567) owns(qs *quest.Session, s *tutorial.Session) bool {
	return qs != nil && r.owner == qs && s != nil && r.scene == s && s.Active && s.Loaded && s.CinematicOnly && !s.PlayerDead() && s.Role == qs.Role.ID && s.Dungeon.ID == catalog.SilentTruthDungeon567 && s.Dungeon.QuestID == catalog.SilentTruthQuest567 && s.Room.ID == catalog.SilentTruthMap567
}
func (r *silentTruthState567) observe(qs *quest.Session, s *tutorial.Session, b []byte) bool {
	if !r.owns(qs, s) || len(b) != 16 || binary.LittleEndian.Uint32(b) != catalog.SilentTruthMovie567 {
		return false
	}
	for _, v := range b[4:] {
		if v != 0 {
			return false
		}
	}
	r.movie = true
	return true
}
func (r *silentTruthState567) leave(qs *quest.Session, s *tutorial.Session) {
	if r.owner == qs && r.scene == s && s != nil {
		r.returned = r.movie && r.owns(qs, s)
		r.scene = nil
	}
}
func (r *silentTruthState567) confirm(qs *quest.Session, s *tutorial.Session, b []byte) ([]quest.Packet, error) {
	if !r.movie || r.owner != qs || !(r.owns(qs, s) || r.returned && s == nil) {
		return nil, fmt.Errorf("silent truth movie not observed")
	}
	return qs.ConfirmSilentTruth567(b)
}
