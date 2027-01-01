package gamewire

import (
	"encoding/binary"
	"time"
)

// The current physical first and third pass editions ended on Dec 10; the
// second ended Oct 22. Retain old receipts; never map this command to career passes.
func RetiredOrdinaryPassClaim567(body []byte, now time.Time) (uint32, bool) {
	if len(body) < 11 || len(body) > 64 {
		return 0, false
	}
	id := binary.LittleEndian.Uint32(body[1:])
	var end time.Time
	switch id {
	case 2763, 2765:
		end = time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC)
	case 2764:
		end = time.Date(2026, 10, 21, 22, 0, 0, 0, time.UTC)
	default:
		return 0, false
	}
	return id, !now.Before(end)
}
