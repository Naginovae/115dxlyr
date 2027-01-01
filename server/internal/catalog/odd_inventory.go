package catalog

// OddInventorySpace and slot ranges are carried over from the verified 56.0.21
// native local implementation. The template type and allowed mounting colors
// are read from the target 56.7 PVF, not inferred from template numbers.
const OddInventorySpace byte = 47

type OddInventoryRule struct {
	real   bool
	colors map[string]bool
	def    Item
}

func ReadOddInventoryRule(def Item) (OddInventoryRule, bool) {
	var out OddInventoryRule
	if def.ID == 0 || def.Stackable || def.Kind != "[odd]" {
		return out, false
	}
	cells := SectionTokens(def.Source, "[mounting slot]")
	if len(cells) == 0 {
		return out, false
	}
	out.colors = map[string]bool{}
	for _, c := range cells {
		if c.Type != 6 || out.colors[c.Text] {
			return OddInventoryRule{}, false
		}
		switch c.Text {
		case "[real]", "[red]", "[blue]", "[green]":
			out.colors[c.Text] = true
		default:
			return OddInventoryRule{}, false
		}
	}
	out.real = out.colors["[real]"]
	if out.real && len(out.colors) != 1 {
		return OddInventoryRule{}, false
	}
	out.def = def
	return out, true
}
func (r OddInventoryRule) BagRange() (uint16, uint16) {
	if r.real {
		return 0, 99
	}
	return 100, 199
}
func (r OddInventoryRule) Fits(slot uint16, level byte, job string) bool {
	if len(r.colors) == 0 {
		return false
	}
	a, b := r.BagRange()
	if slot >= a && slot <= b {
		return true
	}
	if int32(level) < r.def.MinimumLevel {
		return false
	}
	usable := SectionTokens(r.def.Source, "[usable job]")
	allowed := false
	for _, c := range usable {
		if c.Type == 6 && (c.Text == "[all]" || job != "" && c.Text == job) {
			allowed = true
		}
	}
	if !allowed {
		return false
	}
	return r.real && slot == 200 || r.colors["[red]"] && slot >= 201 && slot <= 203 || r.colors["[blue]"] && slot >= 204 && slot <= 206 || r.colors["[green]"] && slot >= 207 && slot <= 208
}
