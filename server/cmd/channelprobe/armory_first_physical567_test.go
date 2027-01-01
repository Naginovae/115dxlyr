package main

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestArmoryFirstPhysicalPreservesProtected567(t *testing.T) {
	a := openArmoryTestCatalog(t)
	s, r := soloStore(t)
	ctx := t.Context()
	worn := map[uint16]uint32{14: 100051414, 15: 100151233, 16: 100101294, 17: 100251245, 18: 100201207, 19: 100301875, 20: 100313578, 21: 100323675, 22: 100346156, 23: 100354181, 25: 100391142}
	for slot, id := range worn {
		wearArmoryTest(t, s, r.ID, slot, id)
	}
	before, e := s.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	b := map[uint16]characters.Item{}
	for _, it := range before {
		b[it.Slot] = it
	}
	if ack, e := a.changeEquipment(s, r, 2474, "first", nil, true); e != nil || ack[0] != 1 {
		t.Fatal(e)
	}
	check := func(set uint32) {
		items, e := s.Items(ctx, r.ID)
		if e != nil || len(items) != 11 {
			t.Fatal(e, len(items))
		}
		for _, it := range items {
			old := b[it.Slot]
			if it.ID != old.ID || it.Durability != old.Durability {
				t.Fatal("instance drift")
			}
			if it.Slot <= 18 {
				if a.baseSet[it.Template] != set {
					t.Fatal("armor not converted", it.Slot, it.Template)
				}
			}
			if it.Slot > 18 && (it.Template != old.Template || !bytes.Equal(old.State, it.State)) {
				t.Fatal("protected item changed", it.Slot)
			}
		}
	}
	check(16203)
	wire := make([]byte, 120)
	binary.LittleEndian.PutUint32(wire[1:], ^uint32(0))
	wire[104] = 1
	for i := 5; i < 103; i += 7 {
		wire[i] = 50
		binary.LittleEndian.PutUint32(wire[i+3:], ^uint32(0))
	}
	binary.LittleEndian.PutUint32(wire[109:], 16204)
	if ack, e := a.changeEquipment(s, r, 2260, "switch", wire, true); e != nil || ack[0] != 1 {
		t.Fatal(e)
	}
	check(16204)
	if _, e := a.changeEquipment(s, r, 2260, "protected", armoryBody(map[uint16]uint32{21: 100323419}, 0), true); e == nil {
		t.Fatal("protected transform accepted")
	}
}
