package gamewire

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func ParseTitleBookMove567(cmd uint16, b []byte) (characters.TitleBookMove567, error) {
	var r characters.TitleBookMove567
	if cmd != 404 && cmd != 405 || len(b) != 20 && len(b) != 24 && len(b) != 32 {
		return r, fmt.Errorf("invalid titlebook request")
	}
	for _, v := range b[20:] {
		if v != 0 {
			return r, fmt.Errorf("invalid titlebook padding")
		}
	}
	space, slot, owner, cat, idx := binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), binary.LittleEndian.Uint32(b[8:]), binary.LittleEndian.Uint32(b[12:]), binary.LittleEndian.Uint32(b[16:])
	if space != 0 && space != 3 || slot > 32767 || cat >= 5 || idx >= catalog.TitleBookStride567 {
		return r, fmt.Errorf("invalid titlebook coordinates")
	}
	return characters.TitleBookMove567{Space: byte(space), Slot: uint16(slot), Owner: owner, BookSlot: uint16(cat*catalog.TitleBookStride567 + idx), Into: cmd == 404}, nil
}
func TitleBookReply567(req characters.TitleBookMove567) []byte {
	b := make([]byte, 17)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], uint32(req.Space))
	binary.LittleEndian.PutUint32(b[5:], uint32(req.Slot))
	binary.LittleEndian.PutUint32(b[9:], uint32(req.BookSlot/catalog.TitleBookStride567))
	binary.LittleEndian.PutUint32(b[13:], uint32(req.BookSlot%catalog.TitleBookStride567))
	return b
}
func TitleBookSync567(category byte, items []characters.Item) ([]byte, error) {
	if category >= 5 {
		return nil, fmt.Errorf("invalid titlebook category")
	}
	var rows []characters.Item
	seen := map[uint16]bool{}
	for _, i := range items {
		if i.Space != 100 || i.Slot/catalog.TitleBookStride567 != uint16(category) {
			continue
		}
		if seen[i.Slot] || i.Template == 0 || len(i.State) != 0 && len(i.State) != 212 {
			return nil, fmt.Errorf("invalid titlebook row")
		}
		seen[i.Slot] = true
		rows = append(rows, i)
	}
	b := make([]byte, (11+35*len(rows)+7)&^7)
	binary.LittleEndian.PutUint32(b[3:], uint32(category))
	binary.LittleEndian.PutUint32(b[7:], uint32(len(rows)))
	for j, i := range rows {
		at := 11 + 35*j
		raw := StoredItemRecord(i)
		binary.LittleEndian.PutUint16(b[at:], i.Slot%catalog.TitleBookStride567)
		copy(b[at+2:at+35], raw[2:35])
		binary.LittleEndian.PutUint32(b[at+2:], i.Template)
		b[at+22] = 4
	}
	return b, nil
}
