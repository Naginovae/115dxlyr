package catalog

import (
	"fmt"
	"math"
	"strconv"

	"dnflocal/internal/pvf"
)

// Proficiency567 is the expert honor level table authored by the current PVF.
// Requirements[i] is the experience needed to advance from level i to i+1.
// It is not the ordinary character-level experience table.
type Proficiency567 struct {
	Requirements       []uint64
	MaxLevelExperience uint64
}
type ProficiencyState567 struct {
	Level      uint32
	Experience uint64
}

func ImportProficiency567(a *pvf.Archive) (Proficiency567, error) {
	if a == nil {
		return Proficiency567{}, fmt.Errorf("missing proficiency PVF")
	}
	cells, err := a.Tokens("etc/honorlevel.etc")
	if err != nil {
		return Proficiency567{}, err
	}
	return parseProficiency567(cells)
}
func parseProficiency567(cells []pvf.Token) (Proficiency567, error) {
	var out Proficiency567
	limit := section(cells, "[maxexp on maxlevel]")
	table := section(cells, "[honor expert exp table]")
	if len(limit) != 1 || limit[0].Type != 0 || limit[0].Value <= 0 || len(table) == 0 || len(table)%2 != 0 || len(table)/2 > 65535 {
		return out, fmt.Errorf("invalid expert honor experience table")
	}
	out.MaxLevelExperience = uint64(limit[0].Value)
	for i := 0; i < len(table); i += 2 {
		if table[i].Type != 0 || table[i].Value != int32(i/2+1) || table[i+1].Type != 6 {
			return Proficiency567{}, fmt.Errorf("invalid honor level index/type")
		}
		n, err := strconv.ParseUint(table[i+1].Text, 10, 63)
		if err != nil || n == 0 {
			return Proficiency567{}, fmt.Errorf("invalid honor requirement at %d", i/2+1)
		}
		out.Requirements = append(out.Requirements, n)
	}
	// The expert grade with [max lv]-1 must begin exactly at the table cap.
	found := false
	for i, t := range cells {
		if t.Type != 3 || t.Text != "[grade info]" {
			continue
		}
		end := i + 1
		for end < len(cells) && !(cells[end].Type == 3 && cells[end].Text == "[/grade info]") {
			end++
		}
		if end == len(cells) {
			return Proficiency567{}, fmt.Errorf("unclosed honor grade")
		}
		lo, hi := section(cells[i+1:end], "[min lv]"), section(cells[i+1:end], "[max lv]")
		if len(lo) != 1 || len(hi) != 1 || lo[0].Type != 0 || hi[0].Type != 0 {
			return Proficiency567{}, fmt.Errorf("invalid honor grade range")
		}
		if hi[0].Value == -1 {
			if found || lo[0].Value != int32(len(out.Requirements)) {
				return Proficiency567{}, fmt.Errorf("honor table cap differs from final expert grade")
			}
			found = true
		}
	}
	if !found {
		return Proficiency567{}, fmt.Errorf("missing final expert honor grade")
	}
	return out, nil
}
func (p Proficiency567) MaxLevel() uint32 { return uint32(len(p.Requirements)) }
func (p Proficiency567) Validate(state ProficiencyState567) error {
	if len(p.Requirements) == 0 || p.MaxLevelExperience == 0 || state.Level > p.MaxLevel() {
		return fmt.Errorf("invalid proficiency level/profile")
	}
	if state.Level == p.MaxLevel() {
		if state.Experience > p.MaxLevelExperience {
			return fmt.Errorf("proficiency experience above cap")
		}
	} else if p.Requirements[state.Level] == 0 || state.Experience >= p.Requirements[state.Level] {
		return fmt.Errorf("proficiency level/experience mismatch")
	}
	return nil
}

// Apply consumes the current level threshold repeatedly, preserving remainder
// and saturating at the explicitly authored max-level experience value.
func (p Proficiency567) Apply(old ProficiencyState567, added uint64) (ProficiencyState567, error) {
	if err := p.Validate(old); err != nil {
		return old, err
	}
	if added == 0 || added > math.MaxInt64-old.Experience {
		return old, fmt.Errorf("invalid proficiency experience grant")
	}
	exp, lv := old.Experience+added, old.Level
	for lv < p.MaxLevel() {
		need := p.Requirements[lv]
		if need == 0 {
			return old, fmt.Errorf("empty honor threshold")
		}
		if exp < need {
			break
		}
		exp -= need
		lv++
	}
	if lv == p.MaxLevel() && exp > p.MaxLevelExperience {
		exp = p.MaxLevelExperience
	}
	return ProficiencyState567{Level: lv, Experience: exp}, nil
}

type ProficiencyCapsule567 struct {
	Template         uint32
	Experience       uint64
	Minimum, Maximum int32
}

// ParseProficiencyCapsule567 derives amounts from the source slot's PVF. It
// accepts all matching item definitions, rather than hard-coding old IDs.
func ParseProficiencyCapsule567(item Item) (ProficiencyCapsule567, bool) {
	var out ProficiencyCapsule567
	if !item.Stackable || item.Kind != "[etc]" || item.ID == 0 {
		return out, false
	}
	c := item.Source.Cells
	effect, kind, jobs := section(c, "[increase status type]"), section(c, "[stackable type]"), section(c, "[usable job]")
	lo, hi := section(c, "[minimum level]"), section(c, "[maximum level]")
	if len(effect) != 2 || effect[0].Type != 6 || effect[0].Text != "[honorExpUp]" || effect[1].Type != 0 || effect[1].Value <= 0 || len(kind) != 2 || kind[0].Type != 6 || kind[0].Text != "[etc]" || kind[1].Type != 0 || len(jobs) != 1 || jobs[0].Type != 6 || jobs[0].Text != "[all]" || len(lo) != 1 || lo[0].Type != 0 || lo[0].Value < -1 || len(hi) != 1 || hi[0].Type != 0 || hi[0].Value <= 0 || hi[0].Value < lo[0].Value {
		return out, false
	}
	return ProficiencyCapsule567{Template: item.ID, Experience: uint64(effect[1].Value), Minimum: lo[0].Value, Maximum: hi[0].Value}, true
}
func (c ProficiencyCapsule567) AllowsLevel(level uint32) bool {
	return c.Template != 0 && c.Experience > 0 && level > 0 && int64(level) >= int64(c.Minimum) && int64(level) <= int64(c.Maximum)
}
