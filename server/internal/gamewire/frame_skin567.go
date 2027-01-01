package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Native N1545 category0 uses two u16 counts and 8-byte permanent records.
// The reference defaultSkinTrailerHex is five zero bytes, padded to 8.
func FrameSkinOwned567(character, account []uint32, expiry ...map[uint32]uint32) ([]byte, error) {
	if len(character) > 65535 || len(account) > 65535 {
		return nil, fmt.Errorf("too many frame skins")
	}
	out := make([]byte, (5+8*(len(character)+len(account))+5+7)&^7)
	at := 1
	for _, ids := range [][]uint32{character, account} {
		binary.LittleEndian.PutUint16(out[at:], uint16(len(ids)))
		at += 2
		seen := map[uint32]bool{}
		for _, id := range ids {
			if id == 0 || id == ^uint32(0) || seen[id] {
				return nil, fmt.Errorf("invalid frame ownership")
			}
			seen[id] = true
			binary.LittleEndian.PutUint32(out[at:], id)
			if len(expiry) != 0 {
				binary.LittleEndian.PutUint32(out[at+4:], expiry[0][id])
			}
			at += 8
		}
	}
	return out, nil
}

// Native N1546 at 0x1472DDC9F/CE2/DD3A reads three u32,
// 0x1472DDD9E reads a u16 raid count followed by u32 raid IDs.
func FrameSkinSelected567(selected [3]uint32, raid []uint32) ([]byte, error) {
	if len(raid) > 65535 {
		return nil, fmt.Errorf("too many selected raid frames")
	}
	out := make([]byte, (15+4*len(raid)+5+7)&^7)
	seen := map[uint32]bool{}
	for i, id := range selected {
		if id == 0 || id == ^uint32(0) || seen[id] {
			return nil, fmt.Errorf("invalid selected frame")
		}
		seen[id] = true
		binary.LittleEndian.PutUint32(out[1+i*4:], id)
	}
	binary.LittleEndian.PutUint16(out[13:], uint16(len(raid)))
	for i, id := range raid {
		if id == 0 || id == ^uint32(0) || seen[id] {
			return nil, fmt.Errorf("invalid selected raid frame")
		}
		seen[id] = true
		binary.LittleEndian.PutUint32(out[15+i*4:], id)
	}
	return out, nil
}
func ParseFrameSkinSelection567(body []byte) (uint32, [20]uint32, error) {
	var ids [20]uint32
	if len(body) != 88 || binary.LittleEndian.Uint32(body) != 0 {
		return 0, ids, fmt.Errorf("invalid frame skin request")
	}
	context := binary.LittleEndian.Uint32(body[4:])
	if context != 0 && context != 4 {
		return 0, ids, fmt.Errorf("invalid frame skin context")
	}
	for i := range ids {
		ids[i] = binary.LittleEndian.Uint32(body[8+i*4:])
	}
	return context, ids, nil
}

// Reference S1565 has success byte followed by the exact 88-byte request and
// five reserved zero bytes. The 56.7.15 native skin reader uses these IDs.
func FrameSkinAck567(body []byte) ([]byte, error) {
	if _, _, err := ParseFrameSkinSelection567(body); err != nil {
		return nil, err
	}
	out := make([]byte, 96)
	out[0] = 1
	copy(out[1:], body)
	return out, nil
}
