package tutorial

import (
	"encoding/binary"
	"errors"
	"testing"

	"dnflocal/internal/catalog"
)

func TestOdysseyRetryKeepsSceneDrop(t *testing.T) {
	g := tutorialOrdinaryGameplay([][7]int32{{1, 200, 10000, 0, 0, 0, 0}})
	g.DropSources = &catalog.OrdinaryDropSources{Monsters: map[uint32][]catalog.OrdinaryWeightedDrop{
		500: {{Item: 1001, Weight: 1}},
		501: {{Item: 1002, Weight: 1}},
	}}
	room := catalog.Room{ID: 12, Monsters: []catalog.Monster{
		{Row: 0, Template: 500, Level: 15, Rank: 3, Team: 100},
		{Row: 1, Template: 501, Level: 15, Rank: 3, Team: 100},
	}}
	s := Session{
		Odyssey: true, Normal: true, Loaded: true, Active: true, Actor: 1,
		Dungeon: catalog.Dungeon{ID: 15, ClearMap: room.ID, ExcludeGoldDrop: true, NoExperience: true},
		Room:    room, Gameplay: g, dropRandom: &tutorialZeroRandom{},
		odysseyMaze: &catalog.OdysseyMaze{Hunt: 501, NonBlocking: map[uint32]map[uint16]bool{room.ID: {4096: true}}},
	}
	calls := 0
	failed := errors.New("retry clear")
	s.OnClear = func(uint32) error {
		calls++
		if calls == 1 {
			return failed
		}
		return nil
	}
	b := make([]byte, 64)
	binary.LittleEndian.PutUint16(b[4:], s.Actor)
	binary.LittleEndian.PutUint16(b, 4096)
	if _, err := s.Handle(39, b); err != nil || len(s.Drops) != 0 || calls != 0 {
		t.Fatalf("dummy paid a reward or cleared: %v", err)
	}
	binary.LittleEndian.PutUint16(b, 4097)
	if _, err := s.Handle(39, b); !errors.Is(err, failed) || s.Completed || len(s.Drops) != 1 {
		t.Fatalf("failed clear %v %+v", err, s.Drops)
	}
	p, err := s.Handle(39, b)
	if err != nil || !s.Completed || len(p) != 3 || p[0].ID != 39 || p[1].ID != 38 || p[2].ID != 31 || len(s.Drops) != 1 || s.Drops[8192].Template != 1002 {
		t.Fatalf("retry %v %+v %+v", err, p, s.Drops)
	}
	if p, err = s.Handle(39, b); err != nil || len(p) != 1 || calls != 2 || len(s.Drops) != 1 {
		t.Fatalf("committed replay %v %+v", err, p)
	}
}

func TestOdysseyEarlyWarpWaitsForFinalDeath(t *testing.T) {
	src := catalog.Room{ID: 10, Monsters: []catalog.Monster{{Template: 500, Level: 15, Team: 100}}}
	dst := catalog.Room{ID: 11, X: 2, Y: 1}
	w := catalog.ConquestWarp{To: [2]byte{dst.X, dst.Y}}
	s := Session{
		Odyssey: true, Normal: true, Loaded: true, Active: true, Actor: 1,
		Dungeon: catalog.Dungeon{Rooms: []catalog.Room{src, dst}, ClearMap: dst.ID},
		Room:    src, odysseyMaze: &catalog.OdysseyMaze{Exits: map[catalog.ConquestWarp]bool{w: true}, Warps: map[catalog.ConquestWarp]bool{w: true}},
	}
	b := make([]byte, 128)
	b[0], b[1] = dst.X, dst.Y
	binary.LittleEndian.PutUint16(b[106:], 240)
	if p, err := s.Handle(45, b); err != nil || len(p) != 0 || s.Room.ID != src.ID {
		t.Fatalf("early warp %v %+v", err, p)
	}
	death := make([]byte, 64)
	binary.LittleEndian.PutUint16(death, 4096)
	p, err := s.Handle(39, death)
	if err != nil || len(p) != 4 || p[2].ID != 45 || p[3].ID != 29 || s.Room.ID != dst.ID || s.Loaded || binary.LittleEndian.Uint16(p[3].Body[19:]) != 240 {
		t.Fatalf("deferred warp %v %+v", err, p)
	}
}
