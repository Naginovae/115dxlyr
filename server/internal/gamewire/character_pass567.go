package gamewire

import "encoding/binary"

// CharacterPassRequest567 preserves the generic activity arguments, including
// padding. Neither pass has a verified mapping from these words to actions.
type CharacterPassRequest567 struct {
	Event uint32
	Words []uint32
}

func characterPassEnvelope567(op uint16, event uint32) int {
	if event != 802 && event != 2698 {
		return 0
	}
	switch op {
	case 680:
		return 8
	case 681:
		return 16
	}
	return 0
}

// ParseCharacterPass567 recognizes only a CN activity envelope for the two
// NewCharacterPass events. C2486 belongs to a different pass system.
func ParseCharacterPass567(op uint16, body []byte) (CharacterPassRequest567, bool) {
	if len(body) < 8 || len(body) > 64 {
		return CharacterPassRequest567{}, false
	}
	event := binary.LittleEndian.Uint32(body)
	if block := characterPassEnvelope567(op, event); block == 0 || len(body)%block != 0 {
		return CharacterPassRequest567{}, false
	}
	req := CharacterPassRequest567{Event: event, Words: make([]uint32, len(body)/4-1)}
	for i := range req.Words {
		req.Words[i] = binary.LittleEndian.Uint32(body[4+i*4:])
	}
	return req, true
}

// CharacterPassReply567 encodes the common CN activity callback only. Use
// code 8 for unrecognized operations and a separate notice for pass status.
// A zero code is reserved for a confirmed, committed action.
func CharacterPassReply567(op uint16, req CharacterPassRequest567, code uint16) []byte {
	if characterPassEnvelope567(op, req.Event) == 0 {
		return nil
	}
	if code != 0 {
		size := 8
		if op == 681 {
			size = 48
		}
		b := make([]byte, size)
		binary.LittleEndian.PutUint16(b[1:], code)
		binary.LittleEndian.PutUint32(b[3:], req.Event)
		return b
	}
	// Success callbacks have ten words. Never trim a nonzero argument.
	for i := 10; i < len(req.Words); i++ {
		if req.Words[i] != 0 {
			return nil
		}
	}
	b := make([]byte, 48)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], req.Event)
	for i, word := range req.Words[:min(10, len(req.Words))] {
		binary.LittleEndian.PutUint32(b[5+i*4:], word)
	}
	return b
}
