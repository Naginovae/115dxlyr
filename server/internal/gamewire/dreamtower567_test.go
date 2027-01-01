package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
	"time"
)

func TestDreamTower567Wire(t *testing.T) {
	r := characters.DreamRun567{Phase: 3, Floor: 2, Progress: 100, Score: 2000000, Elapsed: 50}
	b := DreamTown567([]characters.DreamFloorRecord567{{Floor: 2, Cleared: true, Progress: 100, Score: 2000000}}, nil)
	if len(b) != 279 || binary.LittleEndian.Uint64(b) != 2000000 || b[25] != 1 || binary.LittleEndian.Uint32(b[208:]) != 0xffffffff {
		t.Fatal("town offsets")
	}
	b = DreamState567(r, time.Now())
	if len(b) != 21 || binary.LittleEndian.Uint32(b[4:]) != 1 || binary.LittleEndian.Uint64(b[9:]) != 50 {
		t.Fatal("state offsets")
	}
	if b = DreamMilestones567(50); len(b) != 40 || binary.LittleEndian.Uint32(b[20:]) != 0xffffffff {
		t.Fatal("milestone offsets")
	}
	b = DreamResult567(r)
	if len(b) != 152 || binary.LittleEndian.Uint64(b[144:]) != 2000000 {
		t.Fatal("result offsets")
	}
}
