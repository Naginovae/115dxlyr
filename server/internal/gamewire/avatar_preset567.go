package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func ParseAvatarPreset567(op uint16, b []byte) (characters.AvatarPresetEdit567, error) {
	r := characters.AvatarPresetEdit567{Op: op}
	bad := fmt.Errorf("invalid avatar preset request")
	switch op {
	case 1585:
		if len(b) < 5 {
			return r, bad
		}
		n := binary.LittleEndian.Uint32(b[1:])
		if n < 1 || n > 64 || int(n)+5 > len(b) || bytes.Contains(b[5:5+int(n)], []byte{0}) {
			return r, bad
		}
		r.Page = b[0]
		r.Name = append([]byte(nil), b[5:5+int(n)]...)
	case 1587:
		if len(b) < 2 || b[0] == b[1] {
			return r, bad
		}
		r.Page, r.Other = b[0], b[1]
	case 1586:
		if len(b) == 3 || len(b) == 16 {
			if b[2] == 1 {
				r.Page, r.Reset = b[1], true
				return r, nil
			}
		}
		if (len(b) == 6 || len(b) == 16) && bytes.Equal(b[:4], make([]byte, 4)) && b[5] <= 1 {
			r.Page, r.Reset = b[4], b[5] == 1
			return r, nil
		}
		if (len(b) == 3 || len(b) == 16) && b[2] == 0 {
			r.Page = b[1]
			return r, nil
		}
		return r, bad
	case 2096:
		if len(b) != 218 && len(b) != 224 {
			return r, bad
		}
		r.Page = b[1]
		for i := range r.Refs {
			x := b[2+9*i : 2+9*i+9]
			sel := binary.LittleEndian.Uint32(x[1:])
			slot := binary.LittleEndian.Uint32(x[5:])
			if x[0] == 0 || slot == ^uint32(0) {
				continue
			}
			if sel > 1 || slot > 32767 {
				return r, bad
			}
			space := byte(1)
			if sel == 0 {
				space = 3
			}
			r.Refs[i] = characters.AvatarPresetRef567{Present: true, Space: space, Slot: uint16(slot)}
		}
	default:
		return r, bad
	}
	return r, nil
}
func AvatarPresetResult567(r characters.AvatarPresetEdit567) []byte {
	switch r.Op {
	case 1585:
		b := []byte{1, r.Page}
		b = binary.LittleEndian.AppendUint32(b, uint32(len(r.Name)))
		return append(b, r.Name...)
	case 1586:
		b := make([]byte, 8)
		b[0] = 1
		b[5] = r.Page
		if r.Reset {
			b[6] = 1
		}
		return b
	case 1587:
		return []byte{1, r.Page, r.Other}
	default:
		return []byte{1}
	}
}

// Known 56.0 native 50-byte part row. Optional until the 567 client is verified.
func AvatarPresetSnapshot567(st characters.AvatarPresetState567, owned []characters.Item, page *byte, sockets map[int64][]byte) ([]byte, error) {
	if len(st.Pages) < 1 || len(st.Pages) > 10 {
		return nil, fmt.Errorf("invalid preset pages")
	}
	byID := map[int64]characters.Item{}
	for _, it := range owned {
		if it.ID > 0 && (it.Space == 1 || it.Space == 3 && it.Slot < 12) {
			byID[it.ID] = it
		}
	}
	b := []byte{}
	if page == nil {
		b = append(b, st.Active, byte(len(st.Pages)))
	}
	for n, p := range st.Pages {
		if page != nil && int(*page) != n {
			continue
		}
		if len(p.Name) > 64 {
			return nil, fmt.Errorf("invalid preset name")
		}
		b = append(b, byte(n))
		b = binary.LittleEndian.AppendUint32(b, uint32(len(p.Name)))
		b = append(b, p.Name...)
		b = append(b, 12)
		for pos := byte(0); pos < 12; pos++ {
			main, look := characters.Item{}, characters.Item{}
			for _, x := range p.Bindings {
				if x.Position == pos {
					main = byID[x.Main]
					look = byID[x.Look]
					break
				}
			}
			row := make([]byte, 50)
			row[0] = pos
			binary.LittleEndian.PutUint32(row[1:], ^uint32(0))
			binary.LittleEndian.PutUint32(row[5:], ^uint32(0))
			binary.LittleEndian.PutUint16(row[47:], 65535)
			if main.ID > 0 {
				binary.LittleEndian.PutUint32(row[1:], main.Template)
				binary.LittleEndian.PutUint16(row[9:], main.Durability)
				binary.LittleEndian.PutUint16(row[47:], main.Slot)
				row[49] = main.Space
				if look.ID > 0 {
					binary.LittleEndian.PutUint32(row[5:], look.Template)
				}
				if len(sockets[main.ID]) != 0 && len(sockets[main.ID]) != 30 {
					return nil, fmt.Errorf("invalid avatar socket extent")
				}
				copy(row[17:47], sockets[main.ID])
			}
			b = append(b, row...)
		}
	}
	if page == nil {
		b = append(b, 255, 255, 0, 0)
	} else if int(*page) >= len(st.Pages) {
		return nil, fmt.Errorf("bad preset page")
	}
	return b, nil
}
