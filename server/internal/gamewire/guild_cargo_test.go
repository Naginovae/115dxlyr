package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestGuildCargoNativeRecords(t *testing.T) {
	b, e := GuildCargo261CN(8, []characters.GuildCargoStack{{Slot: 3, Template: 3261, Count: 25}})
	if e != nil || len(b) != 219 || binary.LittleEndian.Uint16(b[7:]) != 3 || binary.LittleEndian.Uint32(b[9:]) != 3261 || binary.LittleEndian.Uint32(b[13:]) != 25 {
		t.Fatal(len(b), e)
	}
	if _, e = GuildCargo261CN(8, []characters.GuildCargoStack{{Slot: 8, Template: 3261, Count: 25}}); e == nil {
		t.Fatal("bad slot accepted")
	}
	h, e := GuildCargo262CN([]characters.GuildCargoLog{{At: 120, Action: 1, Name: "test", Item: 3261, Count: 25}})
	if e != nil || len(h) != 62 || h[35] != 1 || binary.LittleEndian.Uint32(h[36:]) != 120 || binary.LittleEndian.Uint32(h[40:]) != 3261 {
		t.Fatal(len(h), e)
	}
}
