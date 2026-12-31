package characters

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestRoster567PerCharacterExtension(t *testing.T) {
	roles := []Role{
		{ID: 7, Name: "First", Level: 2},
		{ID: 8, Name: "剑士", Slot: 1, Level: 115, StandSlot: 2, Fame: 56789, Worn: []Item{{Space: 3, Slot: 12, Template: 101010373}}},
		{ID: 9, Name: "Third", Slot: 32, Level: 115, Fatigue: 156},
	}
	flags := map[int64]ChannelUnlocks{8: {45: true}, 9: {91: true}}
	for n := 0; n <= len(roles); n++ {
		old, err := ListWithChannelUnlocks(roles[:n], flags)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ListWithChannelUnlocks567(roles[:n], flags)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(old)+4*n || !bytes.Equal(got[:15], old[:15]) ||
			int(binary.LittleEndian.Uint16(got[13:])) != n {
			t.Fatalf("bad roster header or size for %d roles", n)
		}
		at, prev := 15, 15
		for _, role := range roles[:n] {
			name, err := EncodeName(role.Name)
			if err != nil {
				t.Fatal(err)
			}
			size := 116 + len(name) + 35*len(role.Worn)
			if binary.LittleEndian.Uint16(got[at:]) != role.Slot ||
				!bytes.Equal(got[at:at+size], old[prev:prev+size]) ||
				binary.LittleEndian.Uint32(got[at+size:]) != 0 {
				t.Fatalf("bad row for slot %d", role.Slot)
			}
			at += size + 4
			prev += size
		}
		if len(got)-at != 10 || !bytes.Equal(got[at:], old[prev:]) {
			t.Fatal("roster trailer shifted")
		}
	}
}
