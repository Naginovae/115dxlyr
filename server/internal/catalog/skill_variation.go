package catalog

import "slices"

func (p Profession) skillVariationEligible(id uint16, growth, level byte) bool {
	d, ok := p.SkillDefinitions[id]
	if !ok || section(d.Cells, "[combo set]") != nil {
		return false
	}
	required, err := awakeningScalar(d.Cells, "[required level]", 1)
	if err != nil || int32(level) < required {
		return false
	}
	cap, err := awakeningCap(d.Cells, growth, 3)
	return err == nil && cap > 0
}

// The baseline starter catalog predates the third breakthrough. Check the
// newer script index in addition to the normal profession and level rules.
func (p Profession) HasThirdEnhancement567(id uint16, growth, level byte) bool {
	_, ok := slices.BinarySearch(enhancement567[p.ID], id)
	return ok && p.skillVariationEligible(id, growth, level)
}

// HasSkillVariation checks the two independent option groups in the
// profession's skill script. A tooltip mentioning VP is not a grant.
func (p Profession) HasSkillVariation(id uint16, growth, level byte, enhancement bool, choice uint32) bool {
	if choice < 1 || choice > 2 || !p.skillVariationEligible(id, growth, level) {
		return false
	}
	if p.skillRules567 {
		// In the December data all 1,051 third-column targets also have
		// columns 1 and 2, including 71 new level-95 targets and G-2/G-3.
		// Purification still has just the two original columns.
		if enhancement {
			_, ok := slices.BinarySearch(enhancement567[p.ID], id)
			return ok || p.ID == 14 && id == 53
		}
		// Female fighter: the two evolution choices moved to skill 98.
		if p.ID == 1 && (id == 12 || id == 98) {
			return id == 98
		}
	}
	d := p.SkillDefinitions[id]
	tag := []string{"[option1]", "[option2]"}[choice-1]
	if enhancement {
		tag = []string{"[intension1]", "[intension2]"}[choice-1]
	}
	end := "[/" + tag[1:]
	inside, found, closed := false, false, false
	for _, c := range d.Cells {
		if c.Type != 3 {
			continue
		}
		switch c.Text {
		case "[variation point]":
			if inside {
				return false
			}
			inside = true
		case "[/variation point]":
			return inside && found && closed
		case tag:
			if inside {
				found = true
			}
		case end:
			if inside && found {
				closed = true
			}
		}
	}
	return false
}
