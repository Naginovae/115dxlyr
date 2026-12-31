package gamewire

import (
	"encoding/binary"
	"fmt"
)

const (
	displayCapacityCN     = 298
	displaySnapshotSizeCN = 8193
)

// DisplaySnapshotCN builds the uncompressed N2820 account display group.
// Presence is separate from the value, so an explicit 0xffff survives a restore.
func DisplaySnapshotCN(values map[uint16]uint16) ([]byte, error) {
	const presence = 7 + 2*displayCapacityCN
	body := make([]byte, displaySnapshotSizeCN)
	binary.LittleEndian.PutUint16(body[1:], 1) // one group
	body[3], body[4] = 1, 2
	if len(values) != 0 {
		body[5] = 1
	}
	for i := 7; i < presence; i++ {
		body[i] = 0xff
	}
	for key, value := range values {
		if key >= displayCapacityCN {
			return nil, fmt.Errorf("invalid CN display setting key %d", key)
		}
		binary.LittleEndian.PutUint16(body[7+2*key:], value)
		body[presence+key] = 1
	}
	return body, nil
}

// ParseDisplaySettingsCN decodes the changed values in C2377, account scope,
// group 1. Bytes 0 and 3 are opaque and need not be zero.
func ParseDisplaySettingsCN(body []byte) (map[uint16]uint16, error) {
	if len(body) < 8 || len(body) > 3472 || len(body)%8 != 0 {
		return nil, fmt.Errorf("invalid CN display settings size %d", len(body))
	}
	if body[1] != 1 || body[2] != 1 {
		return nil, fmt.Errorf("unexpected CN display scope %d group %d", body[1], body[2])
	}
	count := binary.LittleEndian.Uint32(body[4:])
	if count == 0 || count > displayCapacityCN || int(count)*4 > len(body)-8 {
		return nil, fmt.Errorf("invalid CN display settings count %d", count)
	}
	end := 8 + int(count)*4
	for _, v := range body[end:] {
		if v != 0 {
			return nil, fmt.Errorf("nonzero CN display settings padding")
		}
	}
	values := make(map[uint16]uint16, count)
	for pos := 8; pos < end; pos += 4 {
		key := binary.LittleEndian.Uint16(body[pos:])
		if _, exists := values[key]; exists || key >= displayCapacityCN {
			return nil, fmt.Errorf("invalid or duplicate CN display setting key %d", key)
		}
		values[key] = binary.LittleEndian.Uint16(body[pos+2:])
	}
	return values, nil
}

// DisplaySettingsAckCN echoes validated C2377 rows in request order. Each
// response row ends in 00 03, followed after the list by five zeros and padding.
func DisplaySettingsAckCN(body []byte) ([]byte, error) {
	if _, err := ParseDisplaySettingsCN(body); err != nil {
		return nil, err
	}
	return settingsAckCN(body, true, false), nil
}

// The keyboard and display groups use identical four-byte change rows.
// Preserve the client's order when acknowledging the committed update.
func settingsAckCN(body []byte, account, character bool) []byte {
	const header, stride, trailer = 17, 6, 5
	count := int(binary.LittleEndian.Uint32(body[4:]))
	reply := make([]byte, (header+count*stride+trailer+7)&^7)
	reply[0], reply[1], reply[2] = 1, body[1], body[2]
	if account {
		reply[9] = 1
	}
	if character {
		reply[10] = 1
	}
	binary.LittleEndian.PutUint32(reply[13:], uint32(count))
	for i := range count {
		row := reply[header+i*stride:]
		copy(row[:4], body[8+i*4:])
		row[5] = 3
	}
	return reply
}
