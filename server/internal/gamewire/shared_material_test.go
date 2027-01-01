package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestSharedMaterialNativeSnapshot(t *testing.T) {
	var rows []characters.Item
	for i, id := range catalog.SharedMaterialIDs {
		rows = append(rows, characters.Item{Space: 36, Slot: uint16(363 + i), Template: id, Quantity: uint32(i * 10)})
	}
	b, e := SharedMaterialSnapshot(rows)
	if e != nil || len(b) != 3+17*212 || b[0] != 36 || binary.LittleEndian.Uint16(b[1:]) != 17 {
		t.Fatal(len(b), e)
	}
	for i, r := range rows {
		p := b[3+i*212:]
		if binary.LittleEndian.Uint16(p) != r.Slot || binary.LittleEndian.Uint32(p[2:]) != r.Template || binary.LittleEndian.Uint32(p[6:]) != r.Quantity {
			t.Fatal(i)
		}
	}
	rows[0].Slot = 0
	if _, e = SharedMaterialSnapshot(rows); e == nil {
		t.Fatal("wrong slot accepted")
	}
}

func TestSharedMaterialSplitDoesNotSendPseudoBagRows(t *testing.T) {
	normal := StoredItemRecord(characters.Item{Slot: 125, Template: 999, Quantity: 3})
	shared := StoredItemRecord(characters.Item{Slot: 363, Template: 3033, Quantity: 99})
	if got := ItemList(0, []ItemRecord{normal, shared}, false); len(got) != 215 {
		t.Fatal("upstream prefilter regression")
	}
	// Construct a legacy raw update to verify defensive splitting independently
	// of the newer generator that already excludes pseudo bag rows.
	b := append(append([]byte{0, 2, 0}, normal[:]...), shared[:]...)
	out, changed, e := SplitSharedMaterialUpdate(b)
	if e != nil || !changed || len(out) != 215 || binary.LittleEndian.Uint16(out[1:]) != 1 || binary.LittleEndian.Uint16(out[3:]) != 125 {
		t.Fatal(out, changed, e)
	}
	b = append([]byte{0, 1, 0}, shared[:]...)
	out, changed, e = SplitSharedMaterialUpdate(b)
	if e != nil || !changed || len(out) != 0 {
		t.Fatal(changed, e)
	}
}
