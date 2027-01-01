package gamewire

import (
	"encoding/binary"
	"fmt"
)

type AwakenRequest567 struct {
	Group  uint32
	Space  byte
	Slot   uint16
	Result uint32
}

func DecodeAwaken567(raw []byte) (AwakenRequest567, error) {
	var r AwakenRequest567
	if len(raw) != 16 || raw[1] != 0 {
		return r, fmt.Errorf("awakening reset or unsupported extent")
	}
	r.Group = binary.LittleEndian.Uint32(raw[2:])
	r.Space = raw[6]
	r.Slot = binary.LittleEndian.Uint16(raw[7:])
	r.Result = binary.LittleEndian.Uint32(raw[9:])
	if (r.Space != 0 && r.Space != 3) || r.Slot > 32767 || r.Space == 0 && r.Slot < 9 || r.Result == 0 {
		return r, fmt.Errorf("invalid awaken address")
	}
	return r, nil
}
