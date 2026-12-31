package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// DecodeSkillCommandsCN reads the complete C331 snapshot shared by both skill
// pages. An explicit empty command is distinct from an absent skill ID.
func DecodeSkillCommandsCN(body []byte) (map[uint16][]byte, error) {
	if len(body) == 0 {
		return nil, fmt.Errorf("missing C331 command count")
	}
	count := int(body[0])
	body = body[1:]
	commands := make(map[uint16][]byte, count)
	for range count {
		if len(body) < 3 {
			return nil, fmt.Errorf("truncated C331 skill header")
		}
		id := binary.LittleEndian.Uint16(body)
		n := int(body[2])
		body = body[3:]
		if _, seen := commands[id]; id == 0 || seen {
			return nil, fmt.Errorf("invalid or duplicate C331 skill %d", id)
		}
		if n > len(body) {
			return nil, fmt.Errorf("truncated C331 command for skill %d", id)
		}
		commands[id] = bytes.Clone(body[:n])
		body = body[n:]
	}
	if len(body) > 15 || len(bytes.Trim(body, "\x00")) != 0 {
		return nil, fmt.Errorf("unexpected C331 trailing data")
	}
	return commands, nil
}
