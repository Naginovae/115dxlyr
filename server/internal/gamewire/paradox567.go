package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func ParadoxBoardNotice567(cat catalog.ParadoxCatalog567, b characters.ParadoxBoard567, selector byte) ([]byte, error) {
	if b.Level < 1 || b.Level > 11 || b.Visible>>35 != 0 || b.Cleared&^b.Visible != 0 {
		return nil, fmt.Errorf("invalid paradox state")
	}
	r := make([]byte, 226)
	r[0], r[1] = selector, b.Region
	binary.LittleEndian.PutUint16(r[2:], 1+uint16(b.Region)*257+uint16(b.Preset))
	binary.LittleEndian.PutUint16(r[4:], uint16(b.Preset))
	for a := byte(0); a < 5; a++ {
		for c := byte(0); c < 7; c++ {
			ty, e := cat.Node(b.Region, b.Preset, a, c)
			if e != nil {
				return nil, e
			}
			n := int(a)*7 + int(c)
			off := 6 + n*6
			bit := uint64(1) << uint(n)
			if b.Cleared&bit != 0 {
				r[off] = 2
			} else if b.Visible&bit != 0 {
				r[off] = 1
			}
			r[off+4], r[off+5] = ty, 1
		}
	}
	binary.LittleEndian.PutUint16(r[216:], b.Center)
	binary.LittleEndian.PutUint16(r[218:], b.Side)
	binary.LittleEndian.PutUint16(r[220:], b.Discovery)
	r[224], r[225] = 3, b.Level
	return r, nil
}
func ParadoxMercenaryNotice567(b characters.ParadoxBoard567, roles []characters.Role, server byte) ([]byte, error) {
	if b.Level == 0 || b.Level > 11 || len(b.Peaks) > 20 || server == 0 {
		return nil, fmt.Errorf("invalid mercenary roster")
	}
	byID := map[int64]characters.Role{}
	for _, r := range roles {
		byID[r.ID] = r
	}
	out := make([]byte, 764)
	binary.LittleEndian.PutUint32(out, uint32(b.Level))
	for i := 0; i < 20; i++ {
		at := 4 + i*38
		out[at+4], out[at+35] = 237, 18
		if i >= len(b.Peaks) {
			continue
		}
		p := b.Peaks[i]
		r, ok := byID[p.Role]
		if !ok {
			return nil, fmt.Errorf("stale mercenary role")
		}
		name, e := simplifiedchinese.GBK.NewEncoder().String(r.Name)
		if e != nil || len(name) > 29 {
			return nil, fmt.Errorf("invalid role name")
		}
		binary.LittleEndian.PutUint32(out[at:], p.Points)
		out[at+4] = server
		copy(out[at+5:at+35], []byte(name))
		out[at+35], out[at+36], out[at+37] = r.Profession, r.Growth, r.Awakening
	}
	return out, nil
}
func ParadoxMercenaryEmptyBound567() []byte {
	out := make([]byte, 850)
	for i := 0; i < 25; i++ {
		out[i*34] = 237
		out[i*34+31] = 18
	}
	return out
}
func ParseParadoxDiscovery567(body []byte, region byte) (characters.ParadoxDiscover567, error) {
	r := characters.ParadoxDiscover567{Region: region}
	if len(body) == 8 {
		r.Area, r.Cell = body[2], body[3]
	} else if len(body) == 16 {
		r.Area, r.Cell = body[1], body[2]
	} else {
		return r, fmt.Errorf("bad discovery extent")
	}
	if r.Area >= 5 || r.Cell >= 7 {
		return r, fmt.Errorf("bad discovery cell")
	}
	return r, nil
}
