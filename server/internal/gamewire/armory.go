package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"

	"dnflocal/internal/characters"
)

const EquipmentArmorySize = characters.ArmoryCapacity*8 + 84

// EquipmentArmory serializes the unpacked N2610. The CN notification layer
// compresses the whole fixed-size snapshot. There is no row count prefix.
func EquipmentArmory(stock []characters.ArmoryStock, holyPartSet uint32, stages [5]uint32) ([]byte, error) {
	const table = characters.ArmoryCapacity * 8
	if len(stock) > characters.ArmoryCapacity {
		return nil, fmt.Errorf("too many journal entries")
	}
	b := make([]byte, EquipmentArmorySize)
	put := binary.LittleEndian.PutUint32
	var previous uint32
	for i, r := range stock {
		if r.Template <= previous || r.Template > math.MaxInt32 || r.Count > math.MaxInt32 {
			return nil, fmt.Errorf("invalid or unordered journal stock")
		}
		previous = r.Template
		put(b[i*8:], r.Template)
		put(b[i*8+4:], r.Count)
	}
	put(b[table+60:], holyPartSet)
	for i, stage := range stages {
		if stage > 2 {
			return nil, fmt.Errorf("invalid worn armor stage")
		}
		put(b[table+64+i*4:], stage)
	}
	return b, nil
}
