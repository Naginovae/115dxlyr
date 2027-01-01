package catalog

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
)

type ParadoxPrize567 struct {
	Dungeon, Item, Quantity  uint32
	Center, Side, Discovery  uint16
	Hunt, Relic, FixedRarity bool
}
type ParadoxBattleCatalog567 struct {
	Board   ParadoxCatalog567
	plans   []ParadoxPrize567
	indices []byte
}

func LoadParadoxBattles567(checksum string) (ParadoxBattleCatalog567, error) {
	var r ParadoxBattleCatalog567
	var e error
	r.Board, e = LoadParadox567(checksum)
	if e != nil {
		return r, e
	}
	data, e := base64.StdEncoding.DecodeString(paradoxPrizeRows567)
	if e != nil || len(data)%paradoxPrizeRowSize567 != 0 {
		return r, fmt.Errorf("invalid paradox reward rows")
	}
	r.indices, e = base64.StdEncoding.DecodeString(paradoxPrizeIndices567)
	if e != nil || len(r.indices) != 17500 {
		return r, fmt.Errorf("invalid paradox reward index")
	}
	for len(data) > 0 {
		b := data[:paradoxPrizeRowSize567]
		data = data[paradoxPrizeRowSize567:]
		p := ParadoxPrize567{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), binary.LittleEndian.Uint32(b[8:]), binary.LittleEndian.Uint16(b[12:]), binary.LittleEndian.Uint16(b[14:]), binary.LittleEndian.Uint16(b[16:]), b[18] != 0, b[19] != 0, b[20] != 0}
		if len(r.plans) == 0 {
			if p != (ParadoxPrize567{}) {
				return r, fmt.Errorf("nonzero empty plan")
			}
		} else if p.Dungeon == 0 || (p.Item == 0) != (p.Quantity == 0) || (p.Hunt && p.Relic) || p.FixedRarity && p.Item == 0 {
			return r, fmt.Errorf("invalid prize")
		}
		r.plans = append(r.plans, p)
	}
	for i, ty := range r.Board.Types {
		n := binary.LittleEndian.Uint16(r.indices[2*i:])
		if int(n) >= len(r.plans) || (ty == 0) != (n == 0) {
			return r, fmt.Errorf("paradox node/prize mismatch")
		}
	}
	return r, nil
}
func (r ParadoxBattleCatalog567) Plan(region, preset, area, cell byte) (ParadoxPrize567, error) {
	ty, e := r.Board.Node(region, preset, area, cell)
	if e != nil || ty == 0 || len(r.indices) != 17500 {
		return ParadoxPrize567{}, fmt.Errorf("no playable paradox node")
	}
	at := ((int(region)*5+int(preset))*35 + int(area)*7 + int(cell)) * 2
	idx := int(binary.LittleEndian.Uint16(r.indices[at:]))
	if idx <= 0 || idx >= len(r.plans) {
		return ParadoxPrize567{}, fmt.Errorf("invalid paradox plan index")
	}
	return r.plans[idx], nil
}
func (r ParadoxBattleCatalog567) Prizes() []ParadoxPrize567 {
	return append([]ParadoxPrize567(nil), r.plans[1:]...)
}
