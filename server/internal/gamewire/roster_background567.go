package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func ParseRosterBackground567(b []byte) (characters.RosterBackgroundSelection567, error) {
	var r characters.RosterBackgroundSelection567
	if len(b) != 16 || b[0] > 1 {
		return r, fmt.Errorf("invalid C1725")
	}
	for _, v := range b[5:] {
		if v != 0 {
			return r, fmt.Errorf("invalid C1725 padding")
		}
	}
	r.Image.Category = b[0]
	r.Image.ID = binary.LittleEndian.Uint16(b[1:])
	r.Page = binary.LittleEndian.Uint16(b[3:])
	if r.Image.ID > 32767 || r.Page >= 5 {
		return r, fmt.Errorf("invalid background page or ID")
	}
	return r, nil
}
func RosterBackgroundSnapshot567(s characters.RosterBackgroundState567) ([]byte, error) {
	if len(s.Owned) > 255 {
		return nil, fmt.Errorf("too many backgrounds")
	}
	b := make([]byte, 0, 37+len(s.Owned)*7)
	for _, v := range s.Pages {
		if v.Category > 1 || v.ID > 32767 {
			return nil, fmt.Errorf("invalid background")
		}
		b = append(b, v.Category)
		b = binary.LittleEndian.AppendUint16(b, v.ID)
		b = binary.LittleEndian.AppendUint32(b, 0)
	}
	b = append(b, 0, byte(len(s.Owned)))
	seen := map[uint16]bool{}
	for _, v := range s.Owned {
		if v.Image.Category != 1 || v.Image.ID > 32767 || v.Expires > 2147483647 || seen[v.Image.ID] {
			return nil, fmt.Errorf("invalid owned background")
		}
		seen[v.Image.ID] = true
		b = append(b, 1)
		b = binary.LittleEndian.AppendUint16(b, v.Image.ID)
		b = binary.LittleEndian.AppendUint32(b, v.Expires)
	}
	return append(b, make([]byte, (-len(b))&15)...), nil
}
