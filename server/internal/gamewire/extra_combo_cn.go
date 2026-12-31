package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Native C2347 has one context between the leading selector and padding.
// N2758 restores the same context on both pages. The channel sender handles
// packet alignment, so the two contexts are contiguous without padding.
func DecodeComboPresetCN(body []byte) ([]byte, error) {
	if len(body) != 16 || body[15] != 0 {
		return nil, fmt.Errorf("invalid C2347 preset size or padding")
	}
	return bytes.Clone(body[1:15]), nil
}

func ComboPresetSnapshotCN(preset []byte) ([]byte, error) {
	if len(preset) != 14 {
		return nil, fmt.Errorf("invalid N2758 preset size")
	}
	return bytes.Repeat(preset, 2), nil
}

type ComboCellCN struct {
	Slot  uint16
	Chain []uint16
}

// Dark Knight C500 carries a full page. Its alignment bytes appear only
// at the end of the command, never between the two pages of N433.
func DecodeComboPageCN(op uint16, body []byte) (byte, []ComboCellCN, error) {
	if len(body) < 2 || body[0] > 1 {
		return 0, nil, fmt.Errorf("invalid combo page")
	}
	if op == 502 {
		if len(body) != 16 || len(bytes.Trim(body[1:], "\x00")) != 0 {
			return 0, nil, fmt.Errorf("invalid C502 reset")
		}
		return body[0], nil, nil
	}
	if op != 500 || len(body)%4 != 0 || len(body) > 65536 {
		return 0, nil, fmt.Errorf("invalid C500 size")
	}
	page := body[0]
	cells := make([]ComboCellCN, int(body[1]))
	body = body[2:]
	seen := map[uint16]bool{}
	for i := range cells {
		if len(body) < 3 {
			return 0, nil, fmt.Errorf("truncated C500 slot")
		}
		id, n := binary.LittleEndian.Uint16(body), int(body[2])
		body = body[3:]
		if id == 0 || id > 32767 || seen[id] || len(body) < n*2 {
			return 0, nil, fmt.Errorf("invalid C500 slot %d", id)
		}
		seen[id] = true
		chain := make([]uint16, n)
		for j := range chain {
			chain[j] = binary.LittleEndian.Uint16(body)
			body = body[2:]
			if chain[j] == 0 || chain[j] > 32767 {
				return 0, nil, fmt.Errorf("invalid C500 chain skill")
			}
		}
		cells[i] = ComboCellCN{id, chain}
	}
	if len(body) > 3 || len(bytes.Trim(body, "\x00")) != 0 {
		return 0, nil, fmt.Errorf("invalid C500 padding")
	}
	return page, cells, nil
}

// EncodeComboPageCN encodes a page after validation with DecodeComboPageCN.
// Filtering can remove links but never increases the received lengths.
func EncodeComboPageCN(page byte, cells []ComboCellCN) []byte {
	out := []byte{page, byte(len(cells))}
	for _, cell := range cells {
		out = binary.LittleEndian.AppendUint16(out, cell.Slot)
		out = append(out, byte(len(cell.Chain)))
		for _, id := range cell.Chain {
			out = binary.LittleEndian.AppendUint16(out, id)
		}
	}
	return out
}
