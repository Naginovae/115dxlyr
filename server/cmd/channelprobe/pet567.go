package main

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func petHatchRequest567(b []byte) (uint16, error) {
	if len(b) != 16 || b[0] != 7 || !bytes.Equal(b[3:], make([]byte, 13)) {
		return 0, fmt.Errorf("invalid pet hatch")
	}
	slot := binary.LittleEndian.Uint16(b[1:])
	if slot > 319 {
		return 0, fmt.Errorf("invalid hatch slot")
	}
	return slot, nil
}
func petRenameRequest567(b []byte) (uint16, []byte, error) {
	if len(b) != 16 && len(b) != 32 {
		return 0, nil, fmt.Errorf("invalid rename envelope")
	}
	slot := binary.LittleEndian.Uint16(b)
	length := int(binary.LittleEndian.Uint32(b[3:]))
	if b[2] != 7 || slot < 376 || slot > 431 || length < 1 || length > 19 || len(b) != (7+length+15)&^15 || !bytes.Equal(b[7+length:], make([]byte, len(b)-7-length)) {
		return 0, nil, fmt.Errorf("invalid rename request")
	}
	return slot, b[7 : 7+length], nil
}
func petFeedRequest567(b []byte) (uint16, bool) {
	if len(b) != 16 || b[2] != 7 || binary.LittleEndian.Uint32(b[7:]) != characters.PetFood567 || !bytes.Equal(b[11:], make([]byte, 5)) {
		return 0, false
	}
	slot := binary.LittleEndian.Uint16(b)
	return slot, slot >= 376 && slot <= 431
}
func petFeedReply567(b []byte, ok bool) []byte {
	out := make([]byte, 32)
	if len(b) < 11 {
		return out
	}
	if ok {
		out[0] = 1
		copy(out[1:12], b[:11])
	} else {
		out[1] = 1
		out[3] = b[2]
		copy(out[4:12], b[3:11])
	}
	return out
}
