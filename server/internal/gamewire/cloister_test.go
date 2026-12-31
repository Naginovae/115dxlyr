package gamewire

import (
	"encoding/binary"
	"testing"
)

func TestCloisterRequestAlignment(t *testing.T) {
	for _, size := range []int{2, 21, 33} {
		padded := (size + 7) &^ 7
		for n := 0; n <= padded+8; n++ {
			got := cloisterRequestSize(make([]byte, n), size)
			if got != (n == size || n == padded) {
				t.Fatalf("payload size %d, input %d, accepted %t", size, n, got)
			}
		}
		for i := size; i < padded; i++ {
			buf := make([]byte, padded)
			buf[i] = 1
			if cloisterRequestSize(buf, size) {
				t.Fatalf("accepted nonzero padding at %d for size %d", i, size)
			}
		}
	}
	for _, b := range [][]byte{nil, {0}, {0, 0}, {0, 33}, {64, 10, 0, 0, 0, 1, 0, 0}} {
		if _, err := CloisterCard(b); err == nil {
			t.Fatalf("accepted invalid card %x", b)
		}
	}
	if card, err := CloisterCard([]byte{64, 10, 0, 0, 0, 0, 0, 0}); err != nil || card != 10 {
		t.Fatal(card, err)
	}
	allocation := make([]byte, 40)
	allocation[1] = 1
	binary.LittleEndian.PutUint32(allocation[29:], 10)
	if set, err := CloisterAllocation(allocation); err != nil || set != [7]uint32{6: 10} {
		t.Fatal(set, err)
	}
	allocation[33] = 1
	if _, err := CloisterAllocation(allocation); err == nil {
		t.Fatal("accepted trailing allocation data")
	}
	report := make([]byte, 24)
	binary.LittleEndian.PutUint16(report[1:], 500)
	binary.LittleEndian.PutUint32(report[3:], 10)
	binary.LittleEndian.PutUint32(report[7:], 5)
	if rate, err := CloisterRate(report); err != nil || rate != 500 {
		t.Fatal(rate, err)
	}
	report[7] = 11
	if _, err := CloisterRate(report); err == nil {
		t.Fatal("accepted impossible totals")
	}
}
