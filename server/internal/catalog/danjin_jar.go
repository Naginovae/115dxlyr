package catalog

import (
	"fmt"
	"slices"

	"dnflocal/internal/pvf"
)

const danjinJarScript = "live/else/chn/common/danjinjar/chn_newluckyboxsystem.evt"

// The two draws are independent. Grades uses the wire grade (B=1, A=2,
// S=3) as its selection key, never as a grantable item template.
type DanjinJarPools struct {
	Goods  []BoosterEntry
	Grades []BoosterEntry
	Items  map[uint32][]BoosterEntry
}

func (c *UpgradeTicketCatalog) DanjinJarPools() (DanjinJarPools, error) {
	if c == nil || c.archive == nil {
		return DanjinJarPools{}, fmt.Errorf("danjin jar catalog unavailable")
	}
	s, err := ResolveScript(c.archive, danjinJarScript)
	if err != nil {
		return DanjinJarPools{}, err
	}
	return parseDanjinJar(s.Cells)
}

func danjinGrade(t pvf.Token) uint32 {
	if t.Type == 6 {
		switch t.Text {
		case "grade b":
			return 1
		case "grade a":
			return 2
		case "grade s":
			return 3
		}
	}
	return 0
}

// Unlike [booster info], these rows store item, quantity, weight.
// Graded rows also have an announcement flag, not a fourth reward field.
func danjinPool(v []pvf.Token, stride int) ([]BoosterEntry, error) {
	if len(v) == 0 || len(v)%stride != 0 {
		return nil, fmt.Errorf("invalid danjin reward row count")
	}
	var pool []BoosterEntry
	var total int64
	for i := 0; i < len(v); i += stride {
		row := v[i : i+stride]
		for _, t := range row {
			if t.Type != 0 || t.Value < 0 {
				return nil, fmt.Errorf("invalid danjin reward field")
			}
		}
		if row[0].Value == 0 || row[1].Value == 0 || stride == 4 && row[3].Value > 1 {
			return nil, fmt.Errorf("invalid danjin reward tuple")
		}
		if row[2].Value > 0 {
			pool = append(pool, BoosterEntry{Template: uint32(row[0].Value), Count: uint32(row[1].Value), Weight: uint32(row[2].Value)})
			total += int64(row[2].Value)
		}
	}
	// Each of the four CN pools totals 100000. A truncated but aligned
	// list must not transfer the missing odds to the remaining rewards.
	if total != 100000 {
		return nil, fmt.Errorf("incomplete danjin reward pool (weight %d)", total)
	}
	return pool, nil
}

func parseDanjinJar(cells []pvf.Token) (DanjinJarPools, error) {
	var out DanjinJarPools
	// Read complete sections in order. Section-only lookup would pick
	// the first [item list] three times, giving every grade B rewards.
	take := func(tag string) []pvf.Token {
		if len(cells) == 0 || cells[0].Type != 3 || cells[0].Text != tag {
			return nil
		}
		cells = cells[1:]
		n := 0
		for n < len(cells) && cells[n].Type != 3 {
			n++
		}
		values := cells[:n]
		cells = cells[n:]
		return values
	}
	empty := func(tag string) bool {
		v := take(tag)
		return v != nil && len(v) == 0
	}
	isBox := func(t pvf.Token) bool { return t.Type == 6 && t.Text == "new lucky box" }
	weights := take("[lucky box result grade random]")
	if len(weights) != 7 || !isBox(weights[0]) || !empty("[/lucky box result grade random]") {
		return out, fmt.Errorf("invalid danjin grade table")
	}
	var total int64
	for i := 1; i < len(weights); i += 2 {
		grade, weight := danjinGrade(weights[i]), weights[i+1]
		if grade == 0 || weight.Type != 0 || weight.Value <= 0 || slices.ContainsFunc(out.Grades, func(e BoosterEntry) bool { return e.Template == grade }) {
			return out, fmt.Errorf("invalid danjin grade weight")
		}
		out.Grades = append(out.Grades, BoosterEntry{Template: grade, Weight: uint32(weight.Value), Count: 1})
		total += int64(weight.Value)
	}
	goods := take("[goods item pool]")
	if total != 100000 || len(goods) < 4 || !isBox(goods[0]) || !empty("[/goods item pool]") {
		return out, fmt.Errorf("incomplete danjin grade or goods table")
	}
	var err error
	out.Goods, err = danjinPool(goods[1:], 3)
	if err != nil {
		return out, err
	}
	out.Items = make(map[uint32][]BoosterEntry)
	for empty("[result item group]") {
		box, grade := take("[box type]"), take("[result grade]")
		rows := take("[item list]")
		if len(box) != 1 || !isBox(box[0]) || len(grade) != 1 || !empty("[/item list]") || !empty("[/result item group]") {
			return out, fmt.Errorf("malformed danjin result group")
		}
		id := danjinGrade(grade[0])
		if id == 0 || out.Items[id] != nil {
			return out, fmt.Errorf("unknown or duplicate danjin grade")
		}
		out.Items[id], err = danjinPool(rows, 4)
		if err != nil {
			return out, err
		}
	}
	if len(out.Items) != len(out.Grades) {
		return out, fmt.Errorf("missing danjin grade pool")
	}
	return out, nil
}
