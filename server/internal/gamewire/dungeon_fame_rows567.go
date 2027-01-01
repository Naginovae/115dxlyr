package gamewire

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// N2399 1454f9ec0 clears its entire table before loading u32 count and
// exactly 28 bytes per row. The last dword is discarded by native setter.
// Always publish a complete snapshot; partial packets erase other maps.
func DungeonFameRows567(rows map[uint32][5]uint32) ([]byte, error) {
	if len(rows) == 0 || len(rows) > 100000 {
		return nil, fmt.Errorf("invalid dungeon fame snapshot size")
	}
	ids := make([]uint32, 0, len(rows))
	for id := range rows {
		if id == 0 || id == ^uint32(0) {
			return nil, fmt.Errorf("invalid fame dungeon ID")
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	b := make([]byte, 4, 4+28*len(ids))
	binary.LittleEndian.PutUint32(b, uint32(len(ids)))
	for _, id := range ids {
		b = binary.LittleEndian.AppendUint32(b, id)
		for _, v := range rows[id] {
			if v > 0x7fffffff {
				return nil, fmt.Errorf("invalid native fame")
			}
			b = binary.LittleEndian.AppendUint32(b, v)
		}
		b = binary.LittleEndian.AppendUint32(b, 0x7fffffff)
	}
	return b, nil
}
