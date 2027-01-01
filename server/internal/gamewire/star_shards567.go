package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
)

// Verified former 1.1.0 N2836: twelve real item/count pairs and 8-byte trailer.
func StarShardSnapshot567(counts [12]uint32) []byte {
	b := make([]byte, 104)
	for i, n := range counts {
		binary.LittleEndian.PutUint32(b[i*8:], characters.FirstStarShard567+uint32(i))
		binary.LittleEndian.PutUint32(b[i*8+4:], n)
	}
	return b
}
