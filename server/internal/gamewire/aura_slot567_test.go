package gamewire

import (
	"bytes"
	"testing"
)

func TestAuraSlot567Wire(t *testing.T) {
	b := make([]byte, 16)
	b[2] = 11
	if slot, e := ParseAuraSlot567(b); e != nil || slot != 0 {
		t.Fatal(slot, e)
	}
	b[0], b[1] = 255, 255
	if slot, e := ParseAuraSlot567(b); e != nil || slot != -1 {
		t.Fatal(slot, e)
	}
	b[15] = 1
	if _, e := ParseAuraSlot567(b); e == nil {
		t.Fatal("padding accepted")
	}
	want := make([]byte, 16)
	want[0], want[1] = 1, 11
	if !bytes.Equal(AuraSlotResult567(0), want) {
		t.Fatal("bad success")
	}
	want[0], want[1], want[3] = 0, 1, 11
	if !bytes.Equal(AuraSlotResult567(1), want) {
		t.Fatal("bad fail")
	}
}
