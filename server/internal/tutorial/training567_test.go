package tutorial

import (
	"dnflocal/internal/catalog"
	"encoding/binary"
	"testing"
)

func TestTraining567WireAndNoSettlement(t *testing.T) {
	d := catalog.Dungeon{ID: 100003653, Start: [2]byte{1, 0}, Boss: [2]byte{1, 0}, NoFatigue: true, NoExperience: true, Rooms: []catalog.Room{{ID: 100010442}, {ID: 100010443, X: 1}, {ID: 100010444, X: 2}}}
	s, e := NewTraining567(d, 1)
	if e != nil {
		t.Fatal(e)
	}
	s.FatigueUsed = 18
	s.FatigueLimit = 156
	gate := make([]byte, 8)
	binary.LittleEndian.PutUint32(gate, d.ID)
	sel := make([]byte, 32)
	binary.LittleEndian.PutUint32(sel, d.ID)
	sel[8], sel[9], sel[10] = 1, 255, 255
	if _, e = s.Handle(16, sel); e == nil {
		t.Fatal("ungated")
	}
	p, e := s.Handle(15, gate)
	if e != nil || len(p) != 2 || p[1].ID != 27 || len(p[1].Body) != 45 || p[1].Body[21] != 1 {
		t.Fatal(p, e)
	}
	sel[8] = 0
	if _, e = s.Handle(16, sel); e == nil {
		t.Fatal("nonpractice")
	}
	sel[8] = 1
	p, e = s.Handle(16, sel)
	if e != nil || len(p) != 3 || p[1].ID != 28 || p[1].Body[8] != 1 || p[1].Body[12] != 1 || p[1].Body[16] != 1 || binary.LittleEndian.Uint32(p[2].Body[32:]) != 100010443 {
		t.Fatal(p, e)
	}
	if _, e = s.Handle(37, make([]byte, 16)); e != nil {
		t.Fatal(e)
	}
	move := make([]byte, 128)
	p, e = s.Handle(45, move)
	if e != nil || len(p) != 2 || s.Room.ID != 100010442 {
		t.Fatal(p, e)
	}
	if _, e = s.Handle(37, make([]byte, 16)); e != nil {
		t.Fatal(e)
	}
	move[0] = 2
	p, e = s.Handle(45, move)
	if e != nil || len(p) != 2 || s.Room.ID != 100010444 {
		t.Fatal(p, e)
	}
	if _, e = s.Handle(37, make([]byte, 16)); e != nil {
		t.Fatal(e)
	}
	move[0] = 3
	if _, e = s.Handle(45, move); e == nil {
		t.Fatal("invalid warp")
	}
	for _, c := range []uint16{39, 43, 44, 46, 47, 69, 70, 71, 72, 393} {
		if _, e = s.Handle(c, make([]byte, 128)); e == nil {
			t.Fatal("mutating command", c)
		}
	}
	if s.Completed || s.FatigueUsed != 18 || s.FatigueLimit != 156 || s.CardPhase != 0 || len(s.Drops) != 0 {
		t.Fatal("training mutation")
	}
	s.Exit()
	if s.Active || s.Loaded || s.Gate {
		t.Fatal("exit")
	}
}
