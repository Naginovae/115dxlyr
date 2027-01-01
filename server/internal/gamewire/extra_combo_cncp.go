package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// Local CNCP extension format from the user's 12/30 C# source. This is not
// an official game opcode, and current native PVF lacks these preset IDs.
func DecodeExtraComboCNCP(body []byte, role uint32) ([]characters.ExtraComboPresetCNCP, error) {
	if role == 0 || len(body) < 12 || !bytes.Equal(body[:4], []byte("CNCP")) || binary.LittleEndian.Uint16(body[4:]) != 1 {
		return nil, fmt.Errorf("invalid CNCP header")
	}
	var records [][]byte
	if len(body) == 24 {
		if role > 65535 || uint32(binary.LittleEndian.Uint16(body[6:])) != role {
			return nil, fmt.Errorf("CNCP character mismatch")
		}
		records = append(records, body[8:])
	} else {
		n := int(binary.LittleEndian.Uint16(body[6:]))
		if n > 16 || len(body) != 12+16*n || binary.LittleEndian.Uint32(body[8:]) != role {
			return nil, fmt.Errorf("invalid CNCP batch")
		}
		for i := 0; i < n; i++ {
			records = append(records, body[12+i*16:28+i*16])
		}
	}
	out := make([]characters.ExtraComboPresetCNCP, 0, len(records))
	seen := map[[2]uint16]bool{}
	for _, raw := range records {
		r := characters.ExtraComboPresetCNCP{Page: raw[0], Skill: binary.LittleEndian.Uint16(raw[2:])}
		for i := range r.Entries {
			r.Entries[i] = binary.LittleEndian.Uint16(raw[4+2*i:])
		}
		key := [2]uint16{uint16(r.Page), r.Skill}
		if raw[1] != 0 || binary.LittleEndian.Uint16(raw[14:]) != 0 || !r.Valid() || seen[key] {
			return nil, fmt.Errorf("invalid CNCP row")
		}
		seen[key] = true
		out = append(out, r)
	}
	return out, nil
}
func EncodeExtraComboCNCP(role uint32, records []characters.ExtraComboPresetCNCP) ([]byte, error) {
	if role == 0 || len(records) > 16 {
		return nil, fmt.Errorf("invalid CNCP snapshot")
	}
	body := make([]byte, 12+16*len(records))
	copy(body, []byte("CNCP"))
	binary.LittleEndian.PutUint16(body[4:], 1)
	binary.LittleEndian.PutUint16(body[6:], uint16(len(records)))
	binary.LittleEndian.PutUint32(body[8:], role)
	seen := map[[2]uint16]bool{}
	for i, r := range records {
		key := [2]uint16{uint16(r.Page), r.Skill}
		if !r.Valid() || seen[key] {
			return nil, fmt.Errorf("invalid CNCP snapshot row")
		}
		seen[key] = true
		raw := body[12+i*16:]
		raw[0] = r.Page
		binary.LittleEndian.PutUint16(raw[2:], r.Skill)
		for j, v := range r.Entries {
			binary.LittleEndian.PutUint16(raw[4+2*j:], v)
		}
	}
	return body, nil
}
