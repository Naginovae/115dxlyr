package gamewire

import (
	"encoding/binary"
	"fmt"
)

func DecodeSortLock567(raw []byte) (byte, uint16, error) {
	if len(raw) != 8 {
		return 0, 0, fmt.Errorf("invalid legacy C705/C706 extent")
	}
	space, slot := raw[0], binary.LittleEndian.Uint16(raw[1:])
	if slot > 32767 {
		return 0, 0, fmt.Errorf("invalid sort lock slot")
	}
	return space, slot, nil
}
func EncodeSortLock567(space byte, slot uint16, ok bool) []byte {
	out := make([]byte, 8)
	if !ok {
		binary.LittleEndian.PutUint16(out[1:], 19)
		out[3] = space
		return out
	}
	out[0], out[1] = 1, space
	binary.LittleEndian.PutUint16(out[2:], slot)
	return out
}
