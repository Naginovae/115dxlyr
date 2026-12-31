package gamewire

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestArmoryCreateWire(t *testing.T) {
	b := bytes.Repeat([]byte{0xff}, 64)
	put := binary.LittleEndian.PutUint32
	put(b[1:], 2)
	put(b[5:], 100051317)
	put(b[49:], 100391055)
	req, err := ParseArmoryCreate(b)
	if err != nil || req.MaterialGroup != 2 || len(req.Choices) != 2 ||
		req.Choices[0].BodySlot != 14 || req.Choices[0].Target != 100051317 || req.Choices[1].BodySlot != 25 || req.Choices[1].Target != 100391055 {
		t.Fatal(req, err)
	}
	for _, bad := range [][]byte{nil, b[:63], append(bytes.Clone(b), 0), armoryCreateMalformed(b, 45, 100),
		armoryCreateMalformed(b, 5, 0), armoryCreateMalformed(b, 5, math.MaxInt32+1),
		armoryCreateMalformed(b, 5, 100391055), armoryCreateMalformed(b, 1, 0),
		armoryCreateMalformed(bytes.Repeat([]byte{0xff}, 64), 1, 1)} {
		if _, err := ParseArmoryCreate(bad); err == nil {
			t.Fatalf("invalid create accepted %x", bad)
		}
	}
	for i, ok := range []bool{true, false} {
		want := make([]byte, 16)
		want[i] = 1
		if got := ArmoryCreateResult(ok); !bytes.Equal(got, want) {
			t.Fatalf("C2266 response %x", got)
		}
	}
}

func armoryCreateMalformed(src []byte, offset int, value uint32) []byte {
	b := bytes.Clone(src)
	binary.LittleEndian.PutUint32(b[offset:], value)
	return b
}
