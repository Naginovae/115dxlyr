package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

type ExpertDisjointRequest567 struct {
	Owner uint16
	Space byte
	Slots []uint16
}

// Legacy C235 personal-machine wire, opt-in only for the target client.
func DecodeExpertDisjoint567(b []byte) (ExpertDisjointRequest567, error) {
	var q ExpertDisjointRequest567
	if len(b) < 8 || b[3] == 0 || b[3] > 56 || len(b) != (int(b[3])*2+11)/8*8 {
		return q, fmt.Errorf("invalid expert disjoint envelope")
	}
	q.Owner = binary.LittleEndian.Uint16(b)
	q.Space = b[2]
	seen := map[uint16]bool{}
	for i := 0; i < int(b[3]); i++ {
		slot := binary.LittleEndian.Uint16(b[4+2*i:])
		if slot < 9 || slot > 64 || seen[slot] {
			return q, fmt.Errorf("invalid expert disjoint slot")
		}
		seen[slot] = true
		q.Slots = append(q.Slots, slot)
	}
	for _, v := range b[4+2*len(q.Slots):] {
		if v != 0 {
			return q, fmt.Errorf("invalid expert disjoint padding")
		}
	}
	if q.Space != 0 {
		return q, fmt.Errorf("unsupported personal disjoint space")
	}
	return q, nil
}
func ExpertDisjointReply567(q ExpertDisjointRequest567, rows []characters.DisjointResult, gold, endurance uint32) ([]byte, error) {
	if len(q.Slots) == 0 || len(q.Slots) > 255 || len(rows) > 255 {
		return nil, fmt.Errorf("invalid personal disjoint result")
	}
	b := []byte{1, byte(len(q.Slots))}
	for _, s := range q.Slots {
		b = binary.LittleEndian.AppendUint16(b, s)
	}
	b = append(b, q.Space)
	b = binary.LittleEndian.AppendUint16(b, q.Owner)
	b = append(b, byte(len(rows)))
	for _, r := range rows {
		b = binary.LittleEndian.AppendUint16(b, r.Item.Slot)
		b = binary.LittleEndian.AppendUint32(b, r.Item.Template)
		b = binary.LittleEndian.AppendUint32(b, r.Count)
	}
	b = binary.LittleEndian.AppendUint32(b, gold)
	b = binary.LittleEndian.AppendUint32(b, endurance)
	for len(b)%8 != 0 {
		b = append(b, 0)
	}
	return b, nil
}
