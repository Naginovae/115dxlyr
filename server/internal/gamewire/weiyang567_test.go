package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestCompassInventorySnapshot567(t *testing.T) {
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], 490015175)
	raw[128] = 7
	raw[143] = 9
	i := characters.Item{Space: 48, Slot: 5, Template: 490015175, State: raw}
	p, e := CompassInventorySnapshot567([]characters.Item{i})
	if e != nil || len(p) != 215 || p[0] != 48 || binary.LittleEndian.Uint16(p[1:]) != 1 || binary.LittleEndian.Uint16(p[3:]) != 5 || binary.LittleEndian.Uint32(p[5:]) != i.Template || p[131] != 7 || p[146] != 9 {
		t.Fatal(len(p), e)
	}
	if _, e = CompassInventorySnapshot567([]characters.Item{i, i}); e == nil {
		t.Fatal("duplicate slot accepted")
	}
	i.Quantity = 1
	if _, e = CompassInventorySnapshot567([]characters.Item{i}); e == nil {
		t.Fatal("ordinary stack accepted")
	}
}
