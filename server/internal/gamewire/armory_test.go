package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/characters"
)

func TestEquipmentArmoryLayout(t *testing.T) {
	stock := []characters.ArmoryStock{{Template: 100051304, Count: 0}, {Template: 100401592, Count: 11}}
	stages := [5]uint32{1, 2, 0, 1, 2}
	got, err := EquipmentArmory(stock, 16202, stages)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 16468)
	for offset, v := range map[int]uint32{0: 100051304, 8: 100401592, 12: 11, 16444: 16202, 16448: 1, 16452: 2, 16460: 1, 16464: 2} {
		binary.LittleEndian.PutUint32(want[offset:], v)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("N2610 mismatch, length=%d", len(got))
	}
}

func TestEquipmentArmoryBounds(t *testing.T) {
	for _, stock := range [][]characters.ArmoryStock{
		{{Template: 1}, {Template: 1}},
		{{Template: 0, Count: 1}},
		{{Template: 1, Count: 1 << 31}},
		make([]characters.ArmoryStock, 2049),
	} {
		if b, err := EquipmentArmory(stock, 0, [5]uint32{}); err == nil || b != nil {
			t.Fatal("invalid armory must not serialize")
		}
	}
	stock := make([]characters.ArmoryStock, 2048)
	for i := range stock {
		stock[i] = characters.ArmoryStock{Template: uint32(i + 1), Count: 1}
	}
	b, err := EquipmentArmory(stock, 0, [5]uint32{})
	if err != nil || binary.LittleEndian.Uint32(b[16376:]) != 2048 || binary.LittleEndian.Uint32(b[16380:]) != 1 {
		t.Fatalf("full table: %v", err)
	}
}
