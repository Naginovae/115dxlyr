package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"
)

// C2266 carries 12 item IDs for slots 14..25. Slot 24 is a reserved
// hole. The leading byte and the final eleven bytes are opaque.
func ParseArmoryCreate(p []byte) (ArmoryRequest, error) {
	var req ArmoryRequest
	if len(p) != 64 {
		return req, fmt.Errorf("invalid C2266 extent")
	}
	req.MaterialGroup = int32(binary.LittleEndian.Uint32(p[1:]))
	if req.MaterialGroup <= 0 {
		return ArmoryRequest{}, fmt.Errorf("invalid C2266 material group")
	}
	seen := map[uint32]bool{}
	for i := range 12 {
		id := binary.LittleEndian.Uint32(p[5+4*i:])
		if id == math.MaxUint32 {
			continue
		}
		if i == 10 || id == 0 || id > math.MaxInt32 || seen[id] {
			return ArmoryRequest{}, fmt.Errorf("invalid C2266 equipment at slot %d", 14+i)
		}
		seen[id] = true
		req.Choices = append(req.Choices, ArmoryChoice{BodySlot: uint16(14 + i), Target: id})
	}
	if len(req.Choices) == 0 {
		return ArmoryRequest{}, fmt.Errorf("empty C2266 selection")
	}
	return req, nil
}

func ArmoryCreateResult(ok bool) []byte {
	b := make([]byte, 16)
	if ok {
		b[0] = 1
	} else {
		binary.LittleEndian.PutUint16(b[1:], 1)
	}
	return b
}
