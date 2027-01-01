package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// Actual old 115 C1539/N1524 selection shape. 56.7.15 acceptance is not confirmed.
func DecodeAssaultSelection567(b []byte) (uint32, error) {
	if len(b) != 4 && len(b) != 8 {
		return 0, fmt.Errorf("invalid assault selection")
	}
	if len(b) == 8 && binary.LittleEndian.Uint32(b[4:]) != 0 {
		return 0, fmt.Errorf("invalid assault selection trailer")
	}
	v := binary.LittleEndian.Uint32(b)
	if v == 0 || v > 2147483647 {
		return 0, fmt.Errorf("invalid assault root")
	}
	return v, nil
}
func AssaultStatusBody567(s characters.AssaultStatus567) []byte {
	return []byte{s.Normal, s.Hidden, s.Weekday, 0, 0}
}
func AssaultSelectionBody567(m catalog.AssaultMission567) []byte {
	b := make([]byte, 9)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], m.Dungeon)
	binary.LittleEndian.PutUint32(b[5:], m.Kind)
	return b
}
func AssaultFailure567() []byte { return []byte{0, 236, 0} }
