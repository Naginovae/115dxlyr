package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestAICompanionWire567(t *testing.T) {
	r := characters.Role{ID: 2, Slot: 8, Name: "Birch", Level: 115}
	b := make([]byte, 520)
	b[1] = 2
	binary.LittleEndian.PutUint32(b[23:], 8)
	for i := 1; i < 4; i++ {
		binary.LittleEndian.PutUint32(b[23+4*i:], ^uint32(0))
	}
	slots, e := DecodeAISelection567(b)
	if e != nil || slots[0] != 8 || slots[1] != -1 {
		t.Fatal(slots, e)
	}
	s := AISelection567([]characters.Role{r})
	if len(s) != 522 || binary.LittleEndian.Uint32(s[28:]) != 8 || binary.LittleEndian.Uint32(s[32:]) != ^uint32(0) {
		t.Fatal("selection layout")
	}
	c := AICompanionSnapshot567{Role: r, Stats: make([]byte, 87), Skills: []Skill{{ID: 1, Level: 3, Slot: 0}}, Options: characters.SkillOptions{Enhancement: make([]byte, 21), Evolution: make([]byte, 40)}}
	tag, e := AICompanionTag567(1, []AICompanionSnapshot567{c})
	if e != nil || tag[3] != 1 || tag[4] != 1 || binary.LittleEndian.Uint16(tag[14:]) != 2 {
		t.Fatal(tag, e)
	}
	if _, e = AICompanionTag567(2, []AICompanionSnapshot567{c}); e == nil {
		t.Fatal("self encoded")
	}
	zero, _ := AICompanionTag567(1, nil)
	if _, packed, e := PackNotificationCN(0, 1382, zero); e != nil || !packed {
		t.Fatal("empty bundle must use compressed wire")
	}
}
