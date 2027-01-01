package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Native C857: 16-byte padded request; old SkinSlotCn115 and current frame extent.
func ParseAuraSlot567(b []byte) (int16, error) {
	if len(b) != 16 || binary.LittleEndian.Uint16(b[2:4]) != 11 {
		return 0, fmt.Errorf("invalid aura appearance window")
	}
	for _, x := range b[4:] {
		if x != 0 {
			return 0, fmt.Errorf("invalid aura appearance padding")
		}
	}
	slot := int16(binary.LittleEndian.Uint16(b))
	if slot < -1 {
		return 0, fmt.Errorf("invalid aura voucher source")
	}
	return slot, nil
}
func AuraSlotResult567(code uint16) []byte {
	b := make([]byte, 16)
	if code == 0 {
		b[0] = 1
		binary.LittleEndian.PutUint16(b[1:], 11)
	} else {
		binary.LittleEndian.PutUint16(b[1:], code)
		binary.LittleEndian.PutUint16(b[3:], 11)
	}
	return b
}
