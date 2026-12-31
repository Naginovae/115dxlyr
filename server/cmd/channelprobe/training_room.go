package main

import (
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// The Pungjin NPC and the shortcut request their dungeon directly, away
// from an ordinary gate. Bind the follow-up selection to this town session.
type trainingGate struct {
	town  *world.Session
	scene *tutorial.Session
}

func (g trainingGate) owns(town *world.Session) bool {
	return g.scene != nil && town != nil && g.town == town && !town.Transient && g.scene.Role == town.Role.ID
}

func (g *trainingGate) open(town *world.Session, d catalog.Dungeon, body []byte) ([]tutorial.Packet, error) {
	if town == nil || town.Transient || town.Role.ID <= 0 || !d.TrainingRoom ||
		uint32(town.Role.Level) < d.MinimumLevel || d.QuestID != 0 || !d.NoFatigue || !d.NoExperience {
		return nil, fmt.Errorf("invalid training room or character")
	}
	scene, err := tutorial.NewQuestDungeon(d, uint16(town.Role.ID))
	if err != nil {
		return nil, err
	}
	scene.Store, scene.Role = town.Store, town.Role.ID
	scene.FatigueUsed, scene.FatigueLimit = town.Role.FatigueUsed, town.Role.Fatigue
	packets, err := scene.Handle(15, body)
	if err != nil {
		return nil, err
	}
	*g = trainingGate{town, scene}
	p := town.Position
	return []tutorial.Packet{
		packets[0],
		{Name: "training_gate_area", ID: 23, Body: gamewire.UserArea(scene.Actor, p.Town, 255, p.X, p.Y)},
		{Name: "training_gate_notice", ID: 26, Body: []byte{0}},
		packets[1], orderActor(scene.Actor, 1),
	}, nil
}

func (g *trainingGate) enter(town *world.Session, body []byte) (*tutorial.Session, []tutorial.Packet, error) {
	if !g.owns(town) || len(body) != 32 || binary.LittleEndian.Uint32(body) != g.scene.Dungeon.ID {
		return nil, nil, fmt.Errorf("training selection does not match pending gate")
	}
	scene := g.scene
	packets, err := scene.Handle(16, body)
	if err != nil {
		return nil, nil, err
	}
	*g = trainingGate{}
	return scene, packets, nil
}
