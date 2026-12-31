package characters

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestRosterChannelUnlocks(t *testing.T) {
	roles := []Role{
		{ID: 7, Name: "First", Level: 115, Fame: 12345, StandSlot: 3, Fatigue: 156},
		{ID: 9, Slot: 1, Name: "剑士", Level: 115, Fame: 67890, StandSlot: 2, Fatigue: 156, FatigueUsed: 5,
			Worn: []Item{{Space: 3, Slot: 12, Template: 101010373}, {Space: 3, Slot: 14, Template: 100050241}}},
	}
	base, err := List(roles)
	if err != nil {
		t.Fatal(err)
	}
	// Roster ends with a 10-byte trailer. Derive both tail positions
	// independently of the offsets used by the encoder.
	first := 15 + 116 + 5 - 93
	second := len(base) - 10 - 93
	if base[second+65] != 2 || binary.LittleEndian.Uint32(base[second+68:]) != 67890 ||
		binary.LittleEndian.Uint16(base[second+84:]) != 151 || binary.LittleEndian.Uint32(base[first+68:]) != 12345 {
		t.Fatal("unexpected CN roster layout")
	}
	for _, tc := range []struct {
		typ    uint32
		offset int
	}{
		{45, 34}, {50, 35}, {67, 37}, {68, 37}, {76, 40}, {78, 40}, {81, 42}, {82, 43}, {83, 43}, {84, 44}, {91, 47},
	} {
		got, err := ListWithChannelUnlocks(roles, map[int64]ChannelUnlocks{
			7: {112: true, 0: true}, 9: {tc.typ: true}, 1: {45: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := bytes.Clone(base)
		want[second+tc.offset] = 1
		if !bytes.Equal(got, want) {
			t.Fatalf("type %d must change only the intended character flag", tc.typ)
		}
	}
	got, err := ListWithChannelUnlocks(roles, map[int64]ChannelUnlocks{
		7: {45: true, 82: true, 83: true}, 9: {67: true, 76: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	base[first+34], base[first+43], base[second+37], base[second+40] = 1, 1, 1, 1
	if !bytes.Equal(got, base) {
		t.Fatal("simultaneous flags changed other fields")
	}
}
