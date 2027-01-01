package gamewire

import (
	"encoding/binary"
	"fmt"
)

type AdventureBookRequest567 struct {
	Operation, Book uint32
	Space           byte
	Slot            uint32
}

func DecodeAdventureBook567(b []byte) (AdventureBookRequest567, error) {
	var q AdventureBookRequest567
	if len(b) != 14 && len(b) != 16 {
		return q, fmt.Errorf("invalid 567 adventure envelope")
	}
	for _, v := range b[14:] {
		if v != 0 {
			return q, fmt.Errorf("invalid book padding")
		}
	}
	q = AdventureBookRequest567{binary.LittleEndian.Uint32(b[1:]), binary.LittleEndian.Uint32(b[5:]), b[9], binary.LittleEndian.Uint32(b[10:])}
	if q.Operation != 0 || q.Book > 1 || q.Space != 0 || q.Slot > 360 {
		return q, fmt.Errorf("invalid book operation")
	}
	return q, nil
}
func AdventureBookReply567(success bool, q AdventureBookRequest567, id uint32) []byte {
	b := []byte{1}
	if !success {
		b = binary.LittleEndian.AppendUint16([]byte{0}, 3)
	}
	b = binary.LittleEndian.AppendUint32(b, q.Operation)
	b = binary.LittleEndian.AppendUint32(b, q.Book)
	return binary.LittleEndian.AppendUint32(b, id)
}
