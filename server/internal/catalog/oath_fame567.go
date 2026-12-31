package catalog

import (
	"fmt"
	"math"

	"dnflocal/internal/pvf"
)

type oathPointKey567 struct {
	template  uint32
	awakening byte
}

type oathPointRow567 struct {
	group int32
	value uint32
}

type oathBand567 struct {
	points uint32
	fame   uint32
}

// These are the two independent oath-specific bands in famevalueinfo,
// separate from both the individual item's fame and ordinary equipment sets.
type OathFame567 struct {
	items          map[oathPointKey567]oathPointRow567
	big, remaining []oathBand567
}

func LoadOathFame567(a *pvf.Archive) (*OathFame567, error) {
	if a == nil {
		return nil, fmt.Errorf("missing oath scripts")
	}
	pts, err := a.Tokens("etc/115lvability2/oathpointinfo.cos")
	if err != nil {
		return nil, err
	}
	fame, err := a.Tokens("etc/famevalueinfo.etc")
	if err != nil {
		return nil, err
	}
	return parseOathFame567(pts, fame)
}

func parseOathFame567(pts, fame []pvf.Token) (*OathFame567, error) {
	table, err := textSingleBlock(pts, "table")
	if err != nil {
		return nil, err
	}
	raw, err := textBlockInts(table)
	if err != nil || len(raw) == 0 || len(raw)%4 != 0 {
		return nil, fmt.Errorf("invalid oath point table")
	}
	c := &OathFame567{items: make(map[oathPointKey567]oathPointRow567)}
	for i := 0; i < len(raw); i += 4 {
		id, level, set, points := raw[i], raw[i+1], raw[i+2], raw[i+3]
		key := oathPointKey567{uint32(id), byte(level)}
		if id <= 0 || level < 0 || level > 255 || set < -1 || set == 0 || points <= 0 || points > math.MaxUint32/12 || c.items[key].value != 0 {
			return nil, fmt.Errorf("invalid oath point row for %d at %d", id, level)
		}
		c.items[key] = oathPointRow567{set, uint32(points)}
	}
	// CN 56.7.15 has no flat rarity bonus. Refuse a different rule set
	// instead of double-counting an item's intrinsic fame.
	basic, err := textSingleBlock(fame, "basic oath point")
	if err != nil || len(basic) != 10 {
		return nil, fmt.Errorf("invalid oath rarity table")
	}
	for i, tag := range []string{"rare", "unique", "legendary", "epic", "primeval"} {
		if basic[2*i].Text != tag || basic[2*i+1].Type != 0 || basic[2*i+1].Value != 0 {
			return nil, fmt.Errorf("unsupported oath rarity bonus")
		}
	}
	read := func(label string) ([]oathBand567, error) {
		b, err := textSingleBlock(fame, label)
		if err != nil {
			return nil, err
		}
		v, err := textBlockInts(b)
		if err != nil || len(v) == 0 || len(v)%2 != 0 {
			return nil, fmt.Errorf("invalid [%s]", label)
		}
		var bands []oathBand567
		for i := 0; i < len(v); i += 2 {
			if v[i] <= 0 || v[i+1] < 0 || i >= 2 && (v[i] <= v[i-2] || v[i+1] < v[i-1]) {
				return nil, fmt.Errorf("invalid [%s] row %d", label, i/2)
			}
			bands = append(bands, oathBand567{uint32(v[i]), uint32(v[i+1])})
		}
		return bands, nil
	}
	c.big, err = read("big node by oath point")
	if err != nil {
		return nil, err
	}
	c.remaining, err = read("remaining oath point")
	if err != nil {
		return nil, err
	}
	grade, err := textSingleBlock(pts, "grade list")
	minimum, _, ok := ordinarySingleInt(pts, "[min oath point]")
	if err != nil || !ok || minimum != 1200 || len(grade) != 6*len(c.big) {
		return nil, fmt.Errorf("missing CN oath grade boundary")
	}
	for i, b := range c.big {
		if grade[i*6+1].Type != 0 || grade[i*6+1].Value != int32(b.points) || (b.points >= uint32(minimum)) != (b.fame != 0) {
			return nil, fmt.Errorf("oath grade mismatch at %d", i)
		}
	}
	return c, nil
}

func (c *OathFame567) Points(id uint32, awakening byte) (group int32, points uint32) {
	row := c.items[oathPointKey567{id, awakening}]
	return row.group, row.value
}

func (c *OathFame567) Bonus(points uint32) uint32 {
	var total uint32
	for _, bands := range [][]oathBand567{c.big, c.remaining} {
		for i := len(bands) - 1; i >= 0; i-- {
			if bands[i].points <= points {
				total += bands[i].fame
				break
			}
		}
	}
	return total
}
