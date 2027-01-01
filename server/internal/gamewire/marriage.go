package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func MarriageContext(r characters.MarriageRelation) uint32 {
	if r.ID == 0 {
		return 0
	}
	n := uint32(uint64(r.ID)*2654435761) ^ 0x9e3779b9
	if n == 0 {
		return 1
	}
	return n
}
func MarriageInfo(r characters.MarriageRelation) []byte {
	b := make([]byte, 15)
	binary.LittleEndian.PutUint32(b, MarriageContext(r))
	b[4] = r.State
	binary.LittleEndian.PutUint32(b[6:], uint32(max(0, r.MarriedAt)))
	binary.LittleEndian.PutUint32(b[10:], r.Love)
	b[14] = r.Ring
	return b
}
func MarriageProposalAck(result int32, target uint32, op, a, b byte) []byte {
	out := make([]byte, 12)
	out[0] = 1
	binary.LittleEndian.PutUint32(out[1:], uint32(result))
	binary.LittleEndian.PutUint32(out[5:], target)
	out[9], out[10], out[11] = op, a, b
	return out
}
func MarriageResponse(result int32, target uint32, op, a, b, response byte) []byte {
	out := make([]byte, 12)
	binary.LittleEndian.PutUint32(out, uint32(result))
	binary.LittleEndian.PutUint32(out[4:], target)
	out[8], out[9], out[10], out[11] = op, a, b, response
	return out
}
func MarriageResult(code int32, extra ...byte) []byte {
	out := make([]byte, 5)
	out[0] = 1
	binary.LittleEndian.PutUint32(out[1:], uint32(code))
	return append(out, extra...)
}
func MarriagePartnerCard(context uint32, r characters.Role, items []characters.Item) ([]byte, error) {
	name, e := characters.EncodeName(r.Name)
	if e != nil || len(name) > 29 {
		return nil, fmt.Errorf("invalid marriage partner name")
	}
	b := make([]byte, 98)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[5:], context)
	copy(b[13:43], name)
	b[43], b[44], b[45] = r.Level, r.Profession, r.PackedGrowth()
	for i := 0; i < 13; i++ {
		binary.LittleEndian.PutUint32(b[46+i*4:], ^uint32(0))
	}
	for _, i := range items {
		if i.Space == 3 && i.Slot < 13 {
			binary.LittleEndian.PutUint32(b[46+int(i.Slot)*4:], i.Template)
		}
	}
	return b, nil
}
func MarriageTreeBody(t characters.MarriageTree) []byte {
	b := make([]byte, 13)
	binary.LittleEndian.PutUint32(b, t.Index)
	binary.LittleEndian.PutUint32(b[4:], uint32(t.Expires))
	binary.LittleEndian.PutUint32(b[8:], t.Growth)
	b[12] = t.Waters
	return b
}
func MarriageRoomBody(h characters.MarriageHome) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(h.Room)))
	for _, i := range h.Room {
		b = binary.LittleEndian.AppendUint16(b, i.Position)
		b = binary.LittleEndian.AppendUint32(b, i.Item)
	}
	return append(b, MarriageTreeBody(h.Tree)...)
}
func MarriageStorageBody(h characters.MarriageHome) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(h.Storage)))
	for _, i := range h.Storage {
		b = binary.LittleEndian.AppendUint16(b, i.Slot)
		b = binary.LittleEndian.AppendUint32(b, i.Item)
		b = binary.LittleEndian.AppendUint32(b, i.Count)
	}
	return append(b, 0, 0, 0, 0)
}
