package gamewire

import (
	"encoding/binary"
	"testing"
)

func TestArmoryWindowCN(t *testing.T) {
	b := make([]byte, 120)
	le := binary.LittleEndian
	for i := range 14 {
		le.PutUint32(b[8+i*7:], ^uint32(0))
	}
	b[103], b[108] = 2, 3
	le.PutUint32(b[109:], 0x12131415)
	le.PutUint32(b[1:], 2)
	entry := b[19:26]
	entry[0] = 3
	le.PutUint16(entry[1:], 14)
	le.PutUint32(entry[3:], 100051414)
	req, err := ParseArmoryTransform(b)
	if err != nil || len(req.Choices) != 1 || req.Choices[0] != (ArmoryChoice{BodySlot: 14, Space: 3, Slot: 14, Target: 100051414}) || req.MaterialGroup != 2 {
		t.Fatal(req, err)
	}
	good, bad := req.Result(true), req.Result(false)
	if len(good) != 16 || good[0] != 1 || good[5] != 3 || good[6] != 2 || le.Uint32(good[7:]) != 0x12131415 {
		t.Fatalf("bad success window %x", good)
	}
	if len(bad) != 16 || bad[0] != 0 || le.Uint16(bad[1:]) != 1 || bad[7] != 3 || bad[8] != 2 || le.Uint32(bad[9:]) != 0x12131415 {
		t.Fatalf("bad failure window %x", bad)
	}
	for _, index := range []int{1, 3, 12} {
		v := append([]byte(nil), b...)
		copy(v[5+7*index:], entry)
		if _, err = ParseArmoryTransform(v); err == nil {
			t.Fatalf("invalid source %d accepted", index)
		}
	}
	for _, v := range [][]byte{nil, b[:119], append(b, 0), make([]byte, 120)} {
		if _, err = ParseArmoryTransform(v); err == nil {
			t.Fatal("malformed armory body accepted")
		}
	}
}

func TestArmoryHolySelector(t *testing.T) {
	for _, tc := range []struct {
		body []byte
		want uint32
	}{{nil, 0}, {[]byte{0}, 16201}, {[]byte{12}, 16212}, {[]byte{0, 0x4b, 0x3f, 0, 0}, 16203}, {[]byte{0x54, 0x3f}, 16212}} {
		got, err := ParseHolySet(tc.body)
		if err != nil || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
	for _, v := range [][]byte{{13}, {0xff, 0xff}, {0x49, 0x3f, 0x4b, 0x3f}} {
		if _, err := ParseHolySet(v); err == nil {
			t.Fatal(v)
		}
	}
}
