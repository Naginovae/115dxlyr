package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func SharedMaterialSnapshot(rows []characters.Item) ([]byte, error) {
	if len(rows) != len(catalog.SharedMaterialIDs) {
		return nil, fmt.Errorf("incomplete shared material ledger")
	}
	out := make([]ItemRecord, len(rows))
	for i, r := range rows {
		if r.Space != catalog.SharedMaterialSpace || r.Template != catalog.SharedMaterialIDs[i] || r.Slot != uint16(363+i) || r.Quantity > 2147483647 {
			return nil, fmt.Errorf("invalid shared material row")
		}
		binary.LittleEndian.PutUint16(out[i][:], r.Slot)
		binary.LittleEndian.PutUint32(out[i][2:], r.Template)
		binary.LittleEndian.PutUint32(out[i][6:], r.Quantity)
	}
	return ItemList(catalog.SharedMaterialSpace, out, true), nil
}

// Legacy per-character grant callbacks still emit an N14 main-bag update.
// Never feed pseudo-slots 363..379 to the ordinary bag row reader. Retain
// exact ordinary rows and replace shared rows with a complete space36 snapshot.
func SplitSharedMaterialUpdate(b []byte) ([]byte, bool, error) {
	if len(b) < 3 || b[0] != 0 {
		return b, false, nil
	}
	n := int(binary.LittleEndian.Uint16(b[1:3]))
	if len(b) != 3+212*n {
		return b, false, nil
	}
	normal := make([]ItemRecord, 0, n)
	shared := false
	for i := 0; i < n; i++ {
		r := b[3+212*i : 3+212*(i+1)]
		slot := binary.LittleEndian.Uint16(r)
		id := binary.LittleEndian.Uint32(r[2:])
		if slot >= 363 && slot < 363+uint16(len(catalog.SharedMaterialIDs)) {
			if id != 0 && id != catalog.SharedMaterialIDs[slot-363] {
				return nil, false, fmt.Errorf("shared update slot/template mismatch")
			}
			shared = true
			continue
		}
		var row ItemRecord
		copy(row[:], r)
		normal = append(normal, row)
	}
	if !shared {
		return b, false, nil
	}
	if len(normal) == 0 {
		return nil, true, nil
	}
	return ItemList(0, normal, false), true, nil
}
