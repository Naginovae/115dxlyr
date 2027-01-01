package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func ParseTitleAchievement567(b []byte) (uint32, uint32, error) {
	if len(b) != 8 && len(b) != 16 {
		return 0, 0, fmt.Errorf("invalid C409 extent")
	}
	for _, v := range b[8:] {
		if v != 0 {
			return 0, 0, fmt.Errorf("unexpected C409 extension")
		}
	}
	q, d := binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:])
	if q == 0 || q >= 65535 || d == 0 {
		return 0, 0, fmt.Errorf("invalid achievement progress")
	}
	return q, d, nil
}
func TitleAchievementReply567(q uint32, rem uint16) []byte {
	b := make([]byte, 16)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], q)
	binary.LittleEndian.PutUint32(b[5:], uint32(rem))
	return b
}
func TitleAchievementSync567(rows []characters.TitleAchievement567) ([]byte, error) {
	if len(rows) > 65534 {
		return nil, fmt.Errorf("too many achievements")
	}
	b := make([]byte, (4+10*len(rows)+16+7)&^7)
	binary.LittleEndian.PutUint32(b, uint32(len(rows)))
	seen := map[uint32]bool{}
	for i, r := range rows {
		if r.Quest == 0 || r.Quest >= 65535 || seen[r.Quest] {
			return nil, fmt.Errorf("invalid achievement row")
		}
		seen[r.Quest] = true
		at := 4 + 10*i
		binary.LittleEndian.PutUint32(b[at:], r.Quest)
		binary.LittleEndian.PutUint16(b[at+4:], r.Remaining)
	}
	return b, nil
}
