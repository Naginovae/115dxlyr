package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Native CN115 C81 quality adjustment envelope verified on 56.2.17 by
// EquipmentQualityCn115. Strictly parse; current 56.7 acceptance is required
// before activating an S81 responder. Do not confuse with secret resealing.
type EquipmentQuality81 struct {
	TargetSlot     uint16
	TargetTemplate uint32
	TargetSpace    byte
	BoxSlot        uint16
	Mode, UseVault byte
	BoxTemplate    uint32
}

func DecodeEquipmentQuality81(b []byte) (EquipmentQuality81, error) {
	var q EquipmentQuality81
	if len(b) != 16 || b[15] != 0 {
		return q, fmt.Errorf("unverified C81 body")
	}
	le := binary.LittleEndian
	q = EquipmentQuality81{le.Uint16(b), le.Uint32(b[2:]), b[6], le.Uint16(b[7:]), b[9], b[10], le.Uint32(b[11:])}
	if q.TargetSlot > 32767 || q.TargetTemplate == 0 || q.TargetTemplate == 0xffffffff || q.TargetSpace != 0 && q.TargetSpace != 3 && q.TargetSpace != 7 || q.BoxSlot > 32767 || q.Mode > 1 || q.UseVault > 1 || q.Mode == 0 && q.BoxSlot == 0 && q.UseVault == 0 {
		return q, fmt.Errorf("invalid C81 quality parameters")
	}
	return q, nil
}
func EquipmentQualitySuccess81(slot uint16, remaining uint32) []byte {
	b := make([]byte, 16)
	b[0] = 1
	binary.LittleEndian.PutUint16(b[1:], slot)
	binary.LittleEndian.PutUint32(b[3:], remaining)
	binary.LittleEndian.PutUint16(b[7:], 1)
	return b
}
func EquipmentQualityFailure81(reason uint16) []byte {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint16(b[1:], reason)
	return b
}
