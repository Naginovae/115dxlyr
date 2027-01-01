package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFrameSkin567NativeWire(t *testing.T) {
	// Exact old default N1545: category0 + 3 u32/u32 pairs + account count 0.
	owned, e := FrameSkinOwned567([]uint32{20000, 50000, 60000}, nil)
	if e != nil || len(owned) != 40 {
		t.Fatal(len(owned), e)
	}
	expected := make([]byte, 40)
	binary.LittleEndian.PutUint16(expected[1:], 3)
	for i, id := range []uint32{20000, 50000, 60000} {
		binary.LittleEndian.PutUint32(expected[3+i*8:], id)
	}
	if !bytes.Equal(owned, expected) {
		t.Fatalf("N1545 default %x", owned)
	}
	owned, e = FrameSkinOwned567([]uint32{20000, 50000, 60000, 80000}, []uint32{420000040, 470000000})
	if e != nil || binary.LittleEndian.Uint16(owned[1:]) != 4 || binary.LittleEndian.Uint16(owned[35:]) != 2 || binary.LittleEndian.Uint32(owned[37:]) != 420000040 {
		t.Fatal("ownership framing", e)
	}
	out, e := FrameSkinSelected567([3]uint32{420000040, 50000, 60000}, []uint32{470000000})
	if e != nil || len(out) != 24 || binary.LittleEndian.Uint32(out[1:]) != 420000040 || binary.LittleEndian.Uint32(out[5:]) != 50000 || binary.LittleEndian.Uint32(out[9:]) != 60000 || binary.LittleEndian.Uint16(out[13:]) != 1 || binary.LittleEndian.Uint32(out[15:]) != 470000000 {
		t.Fatalf("N1546 %x %v", out, e)
	}
	req := make([]byte, 88)
	for i, id := range []uint32{420000040, 50000, 60000} {
		binary.LittleEndian.PutUint32(req[8+i*4:], id)
	}
	context, ids, e := ParseFrameSkinSelection567(req)
	if e != nil || context != 0 || ids[2] != 60000 {
		t.Fatal(context, ids, e)
	}
	ack, e := FrameSkinAck567(req)
	if e != nil || len(ack) != 96 || ack[0] != 1 || !bytes.Equal(ack[1:89], req) {
		t.Fatal("S1565", e)
	}
	req[0] = 4
	if _, _, e = ParseFrameSkinSelection567(req); e == nil {
		t.Fatal("weapon selection accepted")
	}
}
