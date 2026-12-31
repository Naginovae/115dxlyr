package gamewire

import (
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
)

type DisjointRequest struct {
	ToolSpace   byte
	ToolSlot    uint16
	Context     uint32
	SourceSlots []uint16
}

// DecodeDisjointRequest follows the current CN op26 writer captured from the
// Delilah machine: tool space, tool slot, context, source-count and u16 slots.
// The transport decryptor retains zero cipher padding to 16 bytes.
func DecodeDisjointRequest(b []byte) (DisjointRequest, error) {
	var out DisjointRequest
	if len(b) < 16 || len(b)%16 != 0 || b[7] == 0 || int(b[7]) > (len(b)-8)/2 {
		return out, fmt.Errorf("invalid disjoint request shape")
	}
	end := 8 + int(b[7])*2
	for _, v := range b[end:] {
		if v != 0 {
			return out, fmt.Errorf("nonzero disjoint transport tail")
		}
	}
	out = DisjointRequest{ToolSpace: b[0], ToolSlot: binary.LittleEndian.Uint16(b[1:]), Context: binary.LittleEndian.Uint32(b[3:])}
	seen := map[uint16]bool{}
	for offset := 8; offset < end; offset += 2 {
		slot := binary.LittleEndian.Uint16(b[offset:])
		if slot < 9 || slot > 64 || seen[slot] {
			return DisjointRequest{}, fmt.Errorf("unsupported disjoint source slot")
		}
		seen[slot] = true
		out.SourceSlots = append(out.SourceSlots, slot)
	}
	if out.ToolSpace != 0 {
		return DisjointRequest{}, fmt.Errorf("unsupported disjoint endpoint")
	}
	return out, nil
}

// DisjointSuccess follows current handler1456c2f60: success, consumed source
// slots, tool endpoint, then repeated reward slot/template/granted rows.
func DisjointSuccess(request DisjointRequest, rewardSlot uint16, rewardTemplate, granted uint32) []byte {
	b := []byte{1, byte(len(request.SourceSlots))}
	for _, slot := range request.SourceSlots {
		b = binary.LittleEndian.AppendUint16(b, slot)
	}
	b = append(b, request.ToolSpace)
	b = binary.LittleEndian.AppendUint16(b, request.ToolSlot)
	b = append(b, 1)
	b = binary.LittleEndian.AppendUint16(b, rewardSlot)
	b = binary.LittleEndian.AppendUint32(b, rewardTemplate)
	return binary.LittleEndian.AppendUint32(b, granted)
}

// DisjointSuccessCN emits the CN115 batch result. The request's 0xffff
// tool sentinel is not echoed. Each destination reports only its delta.
func DisjointSuccessCN(request DisjointRequest, results []characters.DisjointResult, gold uint32) []byte {
	if len(request.SourceSlots) == 0 || len(request.SourceSlots) > 255 || len(results) > 255 {
		return nil
	}
	// Two count bytes, success, a three-byte endpoint, gold and nine
	// reserved bytes follow the CN layout. Zero-fill up to a 16-byte block.
	n := 19 + 2*len(request.SourceSlots) + 10*len(results)
	body := make([]byte, (n+15)&^15)
	body[0], body[1] = 1, byte(len(request.SourceSlots))
	at := 2
	for _, slot := range request.SourceSlots {
		binary.LittleEndian.PutUint16(body[at:], slot)
		at += 2
	}
	body[at], body[at+3] = request.ToolSpace, byte(len(results))
	at += 4
	for _, row := range results {
		binary.LittleEndian.PutUint16(body[at:], row.Item.Slot)
		binary.LittleEndian.PutUint32(body[at+2:], row.Item.Template)
		binary.LittleEndian.PutUint32(body[at+6:], row.Count)
		at += 10
	}
	binary.LittleEndian.PutUint32(body[at:], gold)
	return body
}

func DisjointFailureCN(code byte) []byte {
	body := make([]byte, 16)
	body[1] = code
	return body
}
