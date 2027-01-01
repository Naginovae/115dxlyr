package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestEmber567Wire(t *testing.T) {
	r := characters.EmberRun567{Phase: characters.EmberFighting567, Stage: 1, Route: catalog.EmberRoute567{Dungeons: []uint32{100005302, 100005303, 100005307, 100005311}}, Selected: [6]int16{-1, 2, -1, -1, -1, -1}, HasCards: true, Candidates: [3]uint32{0, 1, 3}, UI: 3}
	b := EmberState567(r)
	if len(b) != 132 || binary.LittleEndian.Uint32(b[8:]) != 100005302 || binary.LittleEndian.Uint16(b[46:]) != 2 || binary.LittleEndian.Uint16(b[104:]) != 0 || binary.LittleEndian.Uint16(b[110:]) != 65535 || binary.LittleEndian.Uint32(b[128:]) != 3 {
		t.Fatal("native source offsets")
	}
	q := []byte{3, 2, 3, 0, 0, 0}
	a, s, c, e := EmberCardRequest567(q)
	if e != nil || a != 3 || s != 2 || c != 3 {
		t.Fatal("native request")
	}
	if _, _, _, e = EmberCardRequest567(append(q, 8)); e == nil {
		t.Fatal("unknown tail")
	}
	if len(EmberMultiplier567(1, 2)) != 5 {
		t.Fatal("multiplier")
	}
}
