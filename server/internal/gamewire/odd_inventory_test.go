package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestOddInventoryReferenceWire(t *testing.T) {
	raw := make([]byte, 212)
	for i := range raw {
		raw[i] = byte(i)
	}
	raw[128], raw[132] = 6, 30
	it := characters.Item{ID: 1, Space: 47, Slot: 200, Template: 400410181, State: raw}
	b, e := OddInventorySnapshot([]characters.Item{it, {ID: 2, Space: 0, Slot: 9, Template: 1}})
	if e != nil || len(b) != 215 || b[0] != 47 || binary.LittleEndian.Uint16(b[1:3]) != 1 || binary.LittleEndian.Uint16(b[3:5]) != 200 || binary.LittleEndian.Uint32(b[5:9]) != it.Template || !bytes.Equal(b[3+128:3+144], raw[128:144]) {
		t.Fatalf("wrong reference shape %x %v", b, e)
	}
	if _, e = OddInventorySnapshot([]characters.Item{it, it}); e == nil {
		t.Fatal("duplicate accepted")
	}
}
