package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestSkyLegacyWire567(t *testing.T) {
	if r, c, e := DecodeSky567(2425, []byte{0, 2}); e != nil || r != 2 || c != 0 {
		t.Fatal(r, c, e)
	}
	if _, _, e := DecodeSky567(2426, []byte{0, 0, 0, 0, 0}); e == nil {
		t.Fatal("zero accel")
	}
	if _, _, e := DecodeSky567(2427, []byte{0, 0}); e == nil {
		t.Fatal("invalid claim")
	}
	r := characters.SkyResult567{State: characters.SkyState567{State: 1, Route: 2, Start: 1234, Accel: 3, Remaining: 45, Weekly: [5]byte{0, 0, 1}}, Used: 2, Reduced: 240, Rewards: []catalog.SkyReward567{{Item: 10415190, Count: 100}}}
	s := SkyInfo567(r.State)
	if len(s) != 19 || s[16] != 1 || binary.LittleEndian.Uint32(s[6:]) != 3 {
		t.Fatal(s)
	}
	if b := SkySuccess567(2425, r); len(b) != 13 || b[3] != 2 {
		t.Fatal(b)
	}
	if b := SkySuccess567(2426, r); len(b) != 15 || binary.LittleEndian.Uint32(b[11:]) != 45 {
		t.Fatal(b)
	}
	if b := SkySuccess567(2427, r); len(b) != 47 || binary.LittleEndian.Uint32(b[7:]) != 10415190 || binary.LittleEndian.Uint32(b[27:]) != 100 {
		t.Fatal(b)
	}
}
