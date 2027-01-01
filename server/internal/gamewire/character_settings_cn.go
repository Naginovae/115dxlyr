package gamewire

import (
	"encoding/binary"
	"fmt"
)

const CharacterSettingsSnapshotSizeCN = 5121

func CharacterSettingCapacityCN(group byte) uint16 {
	switch group {
	case 5:
		return 176
	case 18:
		return 6
	case 19, 20:
		return 128
	default:
		return 0
	}
}

// CharacterSettingsSnapshotCN mirrors the actual C# DungeonGuidesCn115.Restore
// plus CharacterOptionsCn115.AppendToDungeonSettings: a fixed 5121-byte N2821
// with the guide group 5 and the three native character option groups.
// Native 56.7.15 group5 parser at 0x1487d7a50 consumes 3 header bytes and
// 0x211 payload bytes (one byte, 176 uint16 values, 176 presence bytes).
// The old 175-entry C# packet shifts every later group and guide flag.
func CharacterSettingsSnapshotCN(groups map[byte]map[uint16]uint16) ([]byte, error) {
	for g, rows := range groups {
		cap := CharacterSettingCapacityCN(g)
		if cap == 0 || len(rows) > int(cap) {
			return nil, fmt.Errorf("invalid character settings group %d", g)
		}
		for key := range rows {
			if key >= cap {
				return nil, fmt.Errorf("character setting key %d outside group %d", key, g)
			}
		}
	}
	body := make([]byte, CharacterSettingsSnapshotSizeCN)
	binary.LittleEndian.PutUint16(body[1:], 4)
	pos := 3
	for _, g := range []byte{5, 18, 19, 20} {
		cap := int(CharacterSettingCapacityCN(g))
		body[pos] = g
		body[pos+1] = 1
		if g == 18 {
			body[pos+1] = 3
		}
		if len(groups[g]) != 0 {
			body[pos+2] = 1
		}
		for i := pos + 4; i < pos+4+2*cap; i++ {
			body[i] = 0xff
		}
		for k, v := range groups[g] {
			binary.LittleEndian.PutUint16(body[pos+4+2*int(k):], v)
			body[pos+4+2*cap+int(k)] = 1
		}
		pos += 4 + 3*cap
	}
	return body, nil
}

// ParseCharacterSettingsCN handles only proven character-scope C2377 groups.
// The original client also has a specialized group 6 writer, but its semantics
// and capacity are unverified; do not treat that distinct group as group 5.
func ParseCharacterSettingsCN(body []byte) (byte, map[uint16]uint16, error) {
	if len(body) < 8 || len(body)%8 != 0 || body[1] != 0 {
		return 0, nil, fmt.Errorf("invalid character settings body")
	}
	group := body[2]
	cap := CharacterSettingCapacityCN(group)
	count := binary.LittleEndian.Uint32(body[4:])
	if cap == 0 || count == 0 || count > uint32(cap) {
		return 0, nil, fmt.Errorf("invalid character settings group/count %d/%d", group, count)
	}
	end := 8 + int(count)*4
	if (end+7)&^7 != len(body) {
		return 0, nil, fmt.Errorf("character settings count/size mismatch")
	}
	for _, b := range body[end:] {
		if b != 0 {
			return 0, nil, fmt.Errorf("nonzero character settings padding")
		}
	}
	rows := make(map[uint16]uint16, count)
	for i := 8; i < end; i += 4 {
		k := binary.LittleEndian.Uint16(body[i:])
		if _, ok := rows[k]; ok || k >= cap {
			return 0, nil, fmt.Errorf("duplicate or invalid character setting key %d", k)
		}
		rows[k] = binary.LittleEndian.Uint16(body[i+2:])
	}
	return group, rows, nil
}

// CharacterSettingsAckCN matches DungeonGuidesCn115.Saved for group 5.
// Reference character-option groups 18–20 are persisted without an ACK.
func CharacterSettingsAckCN(body []byte) ([]byte, error) {
	group, _, err := ParseCharacterSettingsCN(body)
	if err != nil {
		return nil, err
	}
	if group != 5 {
		return nil, nil
	}
	return settingsAckCN(body, false, true), nil
}
