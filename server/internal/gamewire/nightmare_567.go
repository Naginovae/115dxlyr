package gamewire

import (
	"encoding/binary"
	"fmt"
	"sort"
)

// N2399 56.7.15 native reader 1454f9ec0: u32 count, 28-byte rows.
// The key and five authored fame values feed setter 14793f300; the
// final dword is discarded there and initialized to native INT_MAX.
// The prior 56.2.17 24-byte stride caused an actual channel109 crash.
func NightmareRequiredFame(fame uint32, ids []uint32) ([]byte, error) {
	if fame == 0 || len(ids) == 0 {
		return nil, fmt.Errorf("invalid nightmare fame")
	}
	seen := map[uint32]bool{}
	var unique []uint32
	for _, id := range ids {
		if id == 0 {
			return nil, fmt.Errorf("invalid nightmare dungeon")
		}
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	sort.Slice(unique, func(i, j int) bool { return unique[i] < unique[j] })
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(unique)))
	for _, id := range unique {
		b = binary.LittleEndian.AppendUint32(b, id)
		for range 5 {
			b = binary.LittleEndian.AppendUint32(b, fame)
		}
		b = binary.LittleEndian.AppendUint32(b, 0x7fffffff)
	}
	return b, nil
}
