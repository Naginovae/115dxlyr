package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const hotkeySnapshotSizeCN = 5122

// The normal keyboard and Creator keyboard have separate groups. Group 7
// carries fixed-width chat shortcuts, not key codes or skill commands.
func hotkeyShapeCN(group byte) (slots, width int) {
	switch group {
	case 3, 4:
		return 158, 2
	case 7:
		return 10, 60
	}
	return 0, 0
}

func IsHotkeyGroupCN(group byte) bool {
	n, _ := hotkeyShapeCN(group)
	return n != 0
}

// ParseHotkeysCN reads a C2377 delta. Header bytes 0 and 3 are opaque.
func ParseHotkeysCN(body []byte) (map[uint16][]byte, error) {
	if len(body) < 8 || body[1] > 1 {
		return nil, fmt.Errorf("invalid keyboard header")
	}
	n, width := hotkeyShapeCN(body[2])
	count := binary.LittleEndian.Uint32(body[4:])
	if n == 0 || count > uint32(n) || len(body) != (8+int(count)*(2+width)+7)&^7 {
		return nil, fmt.Errorf("invalid keyboard group or row count")
	}
	rows := make(map[uint16][]byte, count)
	for i := 0; i < int(count); i++ {
		at := 8 + i*(2+width)
		key := binary.LittleEndian.Uint16(body[at:])
		if int(key) >= n || rows[key] != nil {
			return nil, fmt.Errorf("invalid or duplicate keyboard action %d", key)
		}
		rows[key] = bytes.Clone(body[at+2 : at+2+width])
	}
	return rows, nil
}

func HotkeysAckCN(body []byte, account, character bool) ([]byte, error) {
	if _, err := ParseHotkeysCN(body); err != nil {
		return nil, err
	}
	if body[2] == 7 {
		return nil, nil
	}
	return settingsAckCN(body, account, character), nil
}

// N2822 is sent once per scope. Missing and explicitly unbound actions
// both contain ff ff, but only the latter have a presence byte.
func HotkeysSnapshotCN(scope, group byte, rows map[uint16][]byte) ([]byte, error) {
	n, width := hotkeyShapeCN(group)
	if scope > 1 || n == 0 {
		return nil, fmt.Errorf("invalid keyboard scope or group")
	}
	body := make([]byte, hotkeySnapshotSizeCN)
	body[1], body[2], body[3] = scope, group, 3
	if rows != nil {
		body[4] = 1
	}
	if width == 2 {
		for i := 6; i < 6+n*width; i++ {
			body[i] = 0xff
		}
	}
	for k, v := range rows {
		if int(k) >= n || len(v) != width {
			return nil, fmt.Errorf("invalid keyboard entry %d", k)
		}
		copy(body[6+int(k)*width:], v)
		body[6+n*width+int(k)] = 1
	}
	return body, nil
}
