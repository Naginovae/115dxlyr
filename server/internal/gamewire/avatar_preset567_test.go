package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestAvatarPreset567Wire(t *testing.T) {
	b := make([]byte, 224)
	b[2] = 1
	binary.LittleEndian.PutUint32(b[3:], 1)
	binary.LittleEndian.PutUint32(b[7:], 4)
	r, e := ParseAvatarPreset567(2096, b)
	if e != nil || r.Refs[0].Space != 1 || r.Refs[0].Slot != 4 {
		t.Fatal(r, e)
	}
	st := characters.AvatarPresetState567{Active: 0, Pages: []characters.AvatarPresetPage567{{Name: []byte("One"), Bindings: []characters.AvatarPresetBinding567{{Position: 0, Main: 1, Look: 2}}}}}
	items := []characters.Item{{ID: 1, Template: 111, Space: 3, Slot: 0, Durability: 2}, {ID: 2, Template: 222, Space: 1, Slot: 1}}
	wire, e := AvatarPresetSnapshot567(st, items, nil, map[int64][]byte{1: make([]byte, 30)})
	if e != nil || len(wire) != 615 || binary.LittleEndian.Uint32(wire[12:]) != 111 || binary.LittleEndian.Uint32(wire[16:]) != 222 {
		t.Fatal(len(wire), e)
	}
}
