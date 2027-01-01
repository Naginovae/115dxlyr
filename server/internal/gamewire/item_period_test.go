package gamewire

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"dnflocal/internal/characters"
)

func TestPermanentItemRecordProjection(t *testing.T) {
	previous := permanentItemRecords.Load()
	t.Cleanup(func() { permanentItemRecords.Store(previous) })
	SetPermanentItems(false, nil)
	const gift = 490720278
	i := characters.Item{Slot: 66, Template: gift, Quantity: 1}
	usual := StoredItemRecord(i)
	SetPermanentItems(true, []uint32{gift})
	want := usual
	binary.LittleEndian.PutUint32(want[56:60], math.MaxInt32)
	if got := StoredItemRecord(i); got != want {
		t.Fatal("expected renewed stackable duration and no other changes")
	}
	if got := InventoryStateRecord(i); got != usual {
		t.Fatal("renewed duration leaked into a new growth state")
	}
	edit, err := EncodeEquipmentEditSlot(0, int16(i.Slot), usual[:])
	if err != nil || !bytes.Equal(edit[3:215], want[:]) || binary.LittleEndian.Uint32(usual[56:60]) != 0 {
		t.Fatal("equipment edit should renew only the outgoing row", err)
	}
	if v := EquipmentRecord(3, 123, 48); binary.LittleEndian.Uint32(v[56:60]) != 0 {
		t.Fatal("untimed equipment gained a deadline")
	}
	state := EquipmentRecord(12, 123, 48)
	state[10] = 9
	binary.LittleEndian.PutUint32(state[56:60], 10)
	original := bytes.Clone(state[:])
	equipment := characters.Item{Space: 3, Slot: 12, Template: 123, Durability: 48, State: state[:]}
	got := StoredItemRecord(equipment)
	if InventoryStateRecord(equipment) != state {
		t.Fatal("saved instance period changed")
	}
	if binary.LittleEndian.Uint32(got[56:60]) != math.MaxInt32 || got[10] != 9 || !bytes.Equal(state[:], original) {
		t.Fatal("instance period, upgrade or saved data changed incorrectly")
	}
	for _, template := range []uint32{123, gift} {
		active := equipment
		active.Template = template
		active.State = bytes.Clone(original)
		deadline := uint32(time.Now().Add(48 * time.Hour).Unix())
		binary.LittleEndian.PutUint32(active.State[56:60], deadline)
		projected := StoredItemRecord(active)
		if binary.LittleEndian.Uint32(projected[56:60]) != deadline {
			t.Fatal("projection extended an active item deadline", template)
		}
	}
	SetPermanentItems(false, nil)
	if StoredItemRecord(equipment) != state || StoredItemRecord(i) != usual {
		t.Fatal("ordinary periods did not round trip")
	}
}
