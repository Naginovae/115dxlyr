package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func ParseNPCFavor567(b []byte) (characters.NPCFavorRequest567, error) {
	var r characters.NPCFavorRequest567
	if len(b) != 8 && len(b) != 16 {
		return r, fmt.Errorf("invalid favor request size")
	}
	r.Operation = b[0]
	r.Npc = binary.LittleEndian.Uint32(b[1:])
	if r.Npc == 0 || r.Npc > 2147483647 {
		return r, fmt.Errorf("invalid favor NPC")
	}
	if r.Operation == 0 || r.Operation == 2 {
		if len(b) != 8 {
			return r, fmt.Errorf("invalid gift extent")
		}
		r.Space = b[5]
		r.Slot = binary.LittleEndian.Uint16(b[6:])
		return r, nil
	}
	n := int(b[5])
	if r.Operation != 1 || n < 1 || n > 4 || 6+n*2 > len(b) || len(bytes.Trim(b[6+n*2:], "\x00")) != 0 {
		return r, fmt.Errorf("invalid dye request")
	}
	seen := map[byte]bool{}
	for i := 0; i < n; i++ {
		v := characters.NPCFavorColor567{Slot: b[6+i*2], Value: b[7+i*2]}
		if v.Slot > 4 || v.Slot == 4 && v.Value != 0 || seen[v.Slot] {
			return r, fmt.Errorf("invalid dye slot")
		}
		seen[v.Slot] = true
		r.Colors = append(r.Colors, v)
	}
	return r, nil
}
func NPCFavorReply567(r characters.NPCFavorRequest567, result characters.NPCFavorResult567) []byte {
	b := make([]byte, 16)
	b[0], b[1] = 1, r.Operation
	binary.LittleEndian.PutUint32(b[2:], r.Npc)
	if r.Operation == 1 {
		b[6] = byte(len(r.Colors))
		for i, v := range r.Colors {
			b[7+i*2], b[8+i*2] = v.Slot, v.Value
		}
	} else {
		binary.LittleEndian.PutUint16(b[6:], result.Delta)
		binary.LittleEndian.PutUint32(b[8:], result.Total)
	}
	return b
}
func NPCFavorRefusal567() []byte { return []byte{0, 1, 0, 0, 0, 0, 0, 0} }
func NPCFavorSnapshot567(rows []characters.NPCFavorState567) ([]byte, error) {
	if len(rows) > 255 {
		return nil, fmt.Errorf("too many NPCs")
	}
	b := []byte{byte(len(rows))}
	seen := map[uint32]bool{}
	for _, r := range rows {
		if r.Npc == 0 || seen[r.Npc] {
			return nil, fmt.Errorf("invalid NPC state")
		}
		seen[r.Npc] = true
		b = binary.LittleEndian.AppendUint32(b, r.Npc)
		b = binary.LittleEndian.AppendUint32(b, r.Point)
		b = append(b, 0, 4)
		for i, v := range r.Colors {
			b = append(b, byte(i), v)
		}
	}
	return append(b, make([]byte, (-len(b))&7)...), nil
}
