package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestDestiny3Scalar567(t *testing.T) {
	attrs := map[string]float32{"[hp max]": 1000, "[mp max]": 500, "[physical attack]": 100, "[magical attack]": 80, "[physical defense]": 50, "[magical defense]": 40, "[move speed]": 850, "[attack speed]": 850, "[cast speed]": 700}
	body, e := UserInfoAddition565(1, attrs)
	if e != nil {
		t.Fatal(e)
	}
	before := bytes.Clone(body)
	if e = ApplyDestiny3Scalar567(body, 30, 30); e != nil {
		t.Fatal(e)
	}
	le := binary.LittleEndian
	off := 271
	if le.Uint32(body[off:]) != 13000 || le.Uint32(body[off+4:]) != 6500 || le.Uint16(body[off+8:]) != 1300 || le.Uint16(body[off+12:]) != 1040 || le.Uint32(body[off+70:]) != 11500 || le.Uint16(body[off+74:]) != 11500 || le.Uint16(body[off+76:]) != 10000 {
		t.Fatal("invalid scalar projection")
	}
	for _, p := range []int{0, off + 10, off + 14, off + 16, off + 69, off + 78, len(body) - 1} {
		if body[p] != before[p] {
			t.Fatal("other slot modified", p)
		}
	}
	if e = ApplyDestiny3Scalar567(body, 31, 0); e == nil {
		t.Fatal("bad derived rank")
	}
}
