package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func ParseAvatarPresetExpand567(b []byte) (uint16, error) {
	if len(b) != 80 {
		return 0, fmt.Errorf("bad preset expansion request")
	}
	var expected [80]byte
	copy(expected[:2], b[:2])
	binary.LittleEndian.PutUint32(expected[7:], 213)
	expected[63] = 1
	if !bytes.Equal(b, expected[:]) {
		return 0, fmt.Errorf("bad preset expansion fields")
	}
	return binary.LittleEndian.Uint16(b), nil
}
func AvatarPresetExpandReply567(slot, code uint16) []byte {
	b := MoodUnlockReply567(slot, code)
	at := 4
	if code != 0 {
		at = 6
	}
	binary.LittleEndian.PutUint32(b[at:], 213)
	return b
}
