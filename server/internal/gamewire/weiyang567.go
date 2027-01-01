package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// CompassInventorySnapshot567 is the exact earlier local NOTI13 special-bag
// layout. Sending this to 56.7.15 remains opt-in pending a real client trace.
func CompassInventorySnapshot567(items []characters.Item) ([]byte, error) {
	var rows []ItemRecord
	seen := map[uint16]bool{}
	for _, i := range items {
		if i.Space != catalog.WeiyangCompassSpace {
			continue
		}
		if i.Slot >= catalog.WeiyangCompassCapacity || i.Template == 0 || i.Quantity != 0 || len(i.State) != 212 || binary.LittleEndian.Uint32(i.State[2:]) != i.Template || seen[i.Slot] {
			return nil, fmt.Errorf("invalid compass row %d", i.Slot)
		}
		seen[i.Slot] = true
		rows = append(rows, StoredItemRecord(i))
	}
	return ItemList(48, rows, true), nil
}
