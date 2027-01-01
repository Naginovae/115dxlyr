package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type OathReinforcePrice567 struct{ Currency, Amount, Material, Count uint32 }
type OathReinforceTier567 struct {
	Abilities [3]byte
	Price     [2]OathReinforcePrice567
}
type OathReinforceRules567 struct {
	tiers        [9]OathReinforceTier567
	fame         [10]uint32
	paymentValid bool
	choices      [9]byte
	valid        bool
}

func (r *OathReinforceRules567) Valid() bool { return r != nil && r.valid }
func (r *OathReinforceRules567) Allows(level uint32, choices []byte) bool {
	if !r.Valid() || level > 9 || len(choices) != 9 {
		return false
	}
	for i, v := range choices {
		if uint32(i) >= level {
			if v != 0 {
				return false
			}
		} else if v >= r.choices[i] {
			return false
		}
	}
	return true
}
func LoadOathReinforceRules567(a *pvf.Archive) (*OathReinforceRules567, error) {
	if a == nil || a.Snapshot().Checksum != LateQuestResourceSource {
		return nil, fmt.Errorf("missing current oath rules")
	}
	c, e := a.Tokens("etc/115lvability2/oathsystemscript.cos")
	if e != nil {
		return nil, e
	}
	o, e := textSingleBlock(c, "oath reinforce")
	if e != nil || !roadInts(section(o, "[max level available]"), 9) {
		return nil, fmt.Errorf("oath cap mismatch")
	}
	rows, e := textBlocks(o, "level slot")
	if e != nil || len(rows) != 10 {
		return nil, fmt.Errorf("oath slots mismatch: %d %v", len(rows), e)
	}
	r := &OathReinforceRules567{}
	for i, slot := range rows {
		if !roadInts(section(slot, "[index]"), int32(i)) {
			return nil, fmt.Errorf("oath tier index mismatch")
		}
		if i == 0 {
			continue
		}
		n := 0
		for j, t := range slot {
			if t.Type == 3 && t.Text == "[ability type]" {
				if n >= 3 || j+1 >= len(slot) || slot[j+1].Type != 0 || slot[j+1].Value <= 0 || slot[j+1].Value > 255 {
					return nil, fmt.Errorf("oath ability source mismatch")
				}
				r.tiers[i-1].Abilities[n] = byte(slot[j+1].Value)
				n++
			}
		}
		if n != 3 {
			return nil, fmt.Errorf("oath tier choice mismatch")
		}
		r.choices[i-1] = byte(n)
		groups, e := textBlocks(slot, "group")
		if e != nil || len(groups) != 2 {
			return nil, fmt.Errorf("oath price groups mismatch")
		}
		var seen [2]bool
		for _, b := range groups {
			v, e := textBlockInts(b)
			if e != nil || len(v) != 5 || v[0] < 1 || v[0] > 2 || v[1] < 0 || v[2] <= 0 || v[3] <= 0 || v[4] <= 0 || v[1] == v[3] || seen[v[0]-1] {
				return nil, fmt.Errorf("oath price row mismatch")
			}
			seen[v[0]-1] = true
			r.tiers[i-1].Price[v[0]-1] = OathReinforcePrice567{uint32(v[1]), uint32(v[2]), uint32(v[3]), uint32(v[4])}
		}
	}
	ft, e := a.Tokens("etc/famevalueinfo.etc")
	if e != nil {
		return nil, e
	}
	bands, e := textSingleBlock(ft, "oath reinforcement point")
	if e != nil {
		return nil, e
	}
	vals, e := textBlockInts(bands)
	if e != nil || len(vals) != 20 {
		return nil, fmt.Errorf("oath fame table mismatch")
	}
	for i := 0; i < 10; i++ {
		if vals[2*i] != int32(i) || vals[2*i+1] < 0 || i > 0 && uint32(vals[2*i+1]) < r.fame[i-1] {
			return nil, fmt.Errorf("oath fame row mismatch")
		}
		r.fame[i] = uint32(vals[2*i+1])
	}
	r.valid = true
	return r, nil
}

// Payment operations additionally require all three exact current material
// definitions. State-only migration may use the late-story resource subset.
func (r *OathReinforceRules567) ValidatePayments(a *pvf.Archive) error {
	if !r.Valid() || a == nil || a.Snapshot().Checksum != LateQuestResourceSource {
		return fmt.Errorf("oath payment source unavailable")
	}
	scripts, e := roadScripts(a, "stackable", map[uint32]string{10401346: "stackable/10401001/10401346.stk", 10421371: "stackable/10421001/10421371.stk", 10424498: "stackable/10424001/10424498.stk"})
	if e != nil {
		return e
	}
	for id, s := range scripts {
		it, e := ProjectBoxItem(id, s, true)
		if e != nil || it.Kind != "[material]" || it.MinimumLevel != 1 || hasSection(s.Cells, "[stack in account common item inventory]") {
			return fmt.Errorf("oath material definition mismatch %d", id)
		}
		attach := section(s.Cells, "[attach type]")
		want := "[trade]"
		if id == 10401346 {
			want = "[account]"
		}
		if len(attach) != 1 || attach[0].Text != want {
			return fmt.Errorf("oath material binding mismatch")
		}
	}
	for i, t := range r.tiers {
		materials := uint32(10421371)
		if i >= 4 {
			materials = 10424498
		}
		if t.Price[0].Currency != 10401346 || t.Price[1].Currency != 0 || t.Price[0].Material != materials || t.Price[1].Material != materials || t.Price[0].Count != t.Price[1].Count {
			return fmt.Errorf("oath payment templates changed")
		}
	}
	r.paymentValid = true
	return nil
}
func (r *OathReinforceRules567) Price(level, group byte) (OathReinforcePrice567, bool) {
	if !r.Valid() || !r.paymentValid || level < 1 || level > 9 || group < 1 || group > 2 {
		return OathReinforcePrice567{}, false
	}
	return r.tiers[level-1].Price[group-1], true
}
func (r *OathReinforceRules567) Fame(level uint32) uint32 {
	if !r.Valid() || level > 9 {
		return 0
	}
	return r.fame[level]
}
