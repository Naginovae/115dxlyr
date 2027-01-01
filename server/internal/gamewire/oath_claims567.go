package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// Native senders 0x1468e6d3f and 0x1470f20bb transmit five bytes.
// Class1 cipher may expose three padding bytes; ignore the padding only.
func DecodeOathClaim567(code uint16, p []byte) (uint32, error) {
	if len(p) != 5 && len(p) != 8 {
		return 0, fmt.Errorf("invalid oath claim body length")
	}
	switch code {
	case 2405:
		if binary.LittleEndian.Uint32(p) != 0 {
			return 0, fmt.Errorf("unsupported oath acquisition selector")
		}
		return uint32(p[4]), nil
	case 2416:
		return binary.LittleEndian.Uint32(p[1:]), nil
	}
	return 0, fmt.Errorf("unknown oath claim command")
}

// Native N2852 reader 0x1468e3490 consumes count then each
// name(u32 length+bytes), item u32 and unix timestamp u32.
// Empty legacy captures carry the additional 4 zero bytes; only the empty
// snapshot keeps that known wire shape, as a non-empty leading word would
// instead be interpreted as the first name length.
func OathHistoryBody567(rows []characters.OathHistory567) []byte {
	if len(rows) == 0 {
		return make([]byte, 8)
	}
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(rows)))
	for _, r := range rows {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(r.Name)))
		b = append(b, r.Name...)
		b = binary.LittleEndian.AppendUint32(b, r.Item)
		b = binary.LittleEndian.AppendUint32(b, r.CreatedAt)
	}
	return b
}
