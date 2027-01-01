package main

import (
	"encoding/binary"

	"dnflocal/internal/gamewire"
)

// N1361 stores references to the current actor and inventory objects rather
// than just item IDs. C# Cn115BuffSwap.SendAsync compares the character
// projection revision in addition to the bytes. A full projection may replace
// these references even if the stable registration and address never changed.
// Mark it dirty only after a successful local projection send, and reconcile
// once the request's bundle has completed.
func buffProjectionRebuilt567(kind byte, id uint16, payload []byte, role int64) bool {
	if kind != 0 || role <= 0 || role >= 65535 {
		return false
	}
	switch id {
	case 2:
		if gamewire.IsEntry565ActorBasic(payload) {
			return binary.LittleEndian.Uint16(payload[183:185]) == uint16(role)
		}
		if gamewire.IsEntry565ActorDetail(payload) {
			return binary.LittleEndian.Uint16(payload[257:259]) == uint16(role)
		}
	case 13:
		return buffFullInventorySnapshot567(payload)
	}
	return false
}

// Only inventory containers that can hold a buff registration need reconcile.
// These are actual N13 full-list layouts, not N14 deltas or unrelated banks.
func buffFullInventorySnapshot567(b []byte) bool {
	if len(b) < 3 {
		return false
	}
	const rowSize = 212
	switch b[0] {
	case 0, 2:
		return len(b) >= 5 && len(b) == 5+rowSize*int(binary.LittleEndian.Uint16(b[3:5]))
	case 7:
		return len(b) == 3+rowSize*int(binary.LittleEndian.Uint16(b[1:3]))
	case 1:
		if len(b) < 5 {
			return false
		}
		count := int(binary.LittleEndian.Uint16(b[3:5]))
		tail := b[5:]
		for j := 0; j < count; j++ {
			if len(tail) < rowSize {
				return false
			}
			tail = tail[rowSize:]
			// Both length-prefixed avatar blocks, including dye, are followed
			// by the native u32 extension.
			for k := 0; k < 2; k++ {
				if len(tail) < 4 {
					return false
				}
				n := uint64(binary.LittleEndian.Uint32(tail[:4]))
				tail = tail[4:]
				if n > uint64(len(tail)) {
					return false
				}
				tail = tail[int(n):]
			}
			if len(tail) < 4 {
				return false
			}
			tail = tail[4:]
		}
		return len(tail) == 0
	}
	return false
}
