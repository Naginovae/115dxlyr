package catalog

import (
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
)

type realOddFameRule567 struct {
	min, max int32
	tier     uint32
}
type RealOddFame567 struct {
	rules   map[byte]realOddFameRule567
	maximum map[uint32]uint32
}

func LoadRealOddFame567(a *pvf.Archive) (*RealOddFame567, error) {
	t, err := a.Tokens("etc/gcontents/200618_miangdevilpalace/odddata.etc")
	if err != nil {
		return nil, err
	}
	reals, err := textSingleBlock(t, "real odd data")
	if err != nil || len(reals) == 0 || len(reals)%10 != 0 {
		return nil, fmt.Errorf("invalid real odd fame rules")
	}
	fame, err := textSingleBlock(t, "max fame by tier")
	if err != nil || len(fame) == 0 || len(fame)%2 != 0 {
		return nil, fmt.Errorf("invalid odd fame tier rules")
	}
	out := &RealOddFame567{rules: map[byte]realOddFameRule567{}, maximum: map[uint32]uint32{}}
	for i := 0; i < len(fame); i += 2 {
		if fame[i].Type != 0 || fame[i].Value <= 0 || fame[i+1].Type != 0 || fame[i+1].Value < 0 {
			return nil, fmt.Errorf("invalid odd fame tier")
		}
		key := uint32(fame[i].Value)
		if _, ok := out.maximum[key]; ok {
			return nil, fmt.Errorf("duplicate odd fame tier")
		}
		out.maximum[key] = uint32(fame[i+1].Value)
	}
	for i := 0; i < len(reals); i += 10 {
		r := reals[i : i+10]
		code := weiyangOptionCodes567[r[0].Text]
		if r[0].Type != 6 || code == 0 || r[1].Type != 6 || r[1].Text != "[real]" || r[2].Type != 0 || r[3].Type != 0 || r[2].Value < -128 || r[3].Value > 127 || r[2].Value > r[3].Value || r[9].Type != 0 || r[9].Value < 0 {
			return nil, fmt.Errorf("unsupported real odd rule %v", r[0].Text)
		}
		if _, ok := out.rules[code]; ok {
			return nil, fmt.Errorf("duplicate real odd rule %d", code)
		}
		out.rules[code] = realOddFameRule567{r[2].Value, r[3].Value, uint32(r[9].Value)}
	}
	return out, nil
}
func (c *RealOddFame567) OptionFame(def Item, state []byte) (uint32, error) {
	if c == nil || def.Kind != "[odd]" || len(state) != 212 || binary.LittleEndian.Uint32(state[2:]) != def.ID {
		return 0, fmt.Errorf("invalid real odd item")
	}
	mount := section(def.Source.Cells, "[mounting slot]")
	if len(mount) != 1 || mount[0].Type != 6 || mount[0].Text != "[real]" {
		return 0, fmt.Errorf("not a real jade")
	}
	tier, present, valid := ordinarySingleInt(def.Source.Cells, "[grade]")
	if !present || !valid || tier <= 0 {
		return 0, fmt.Errorf("invalid real odd tier")
	}
	var total uint32
	for i := 0; i < 4; i++ {
		id, value := state[128+i], int32(int8(state[132+i]))
		if id == 0 && value == 0 {
			continue
		}
		r, ok := c.rules[id]
		if !ok || value < r.min || value > r.max {
			return 0, fmt.Errorf("invalid real odd option %d/%d", id, value)
		}
		if value <= 0 {
			continue
		}
		maximum, ok := c.maximum[r.tier]
		if !ok {
			maximum, ok = c.maximum[uint32(tier)]
		}
		if !ok || r.max <= 0 {
			return 0, fmt.Errorf("missing real odd fame tier")
		}
		total += uint32(value) * maximum / uint32(r.max)
	}
	return total, nil
}
