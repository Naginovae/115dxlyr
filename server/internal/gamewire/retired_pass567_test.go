package gamewire

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestRetiredOrdinaryPass567(t *testing.T) {
	b := make([]byte, 11)
	b[5] = 1
	b[6] = 0
	binary.LittleEndian.PutUint32(b[7:], 40)
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, id := range []uint32{2763, 2764, 2765} {
		binary.LittleEndian.PutUint32(b[1:], id)
		if got, ok := RetiredOrdinaryPassClaim567(b, now); !ok || got != id {
			t.Fatal(id)
		}
	}
	for _, id := range []uint32{802, 2698, 2762, 4171} {
		binary.LittleEndian.PutUint32(b[1:], id)
		if _, ok := RetiredOrdinaryPassClaim567(b, now); ok {
			t.Fatal("unrelated pass", id)
		}
	}
}
