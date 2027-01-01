package main

import (
	"encoding/binary"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// A complete 56.7.15 mode1 N2 already owns the actual worn creature objects.
// The native N2 reader recalculates candidate fame (143cf0de6 -> 1434e3430).
// Re-registering either creature body slot in a following N14 can destroy
// that object, leaving the native candidate weak reference expired. Do not
// repeat the unchanged pet body rows; actual C19 moves still send their
// endpoint changes, and N2 still contains every worn row and all real stats.
func wornRowsAfterActorDetail567(items []characters.Item) []gamewire.SpaceRow {
	rows := spaceRowsFor(items, 3)
	out := rows[:0]
	for _, row := range rows {
		slot := binary.LittleEndian.Uint16(row.Record[:2])
		if slot == 26 || slot == 33 {
			continue
		}
		out = append(out, row)
	}
	return out
}
