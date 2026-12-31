package catalog

import (
	"fmt"
	"maps"
	"math"
	"strings"
)

// Destiny3Combat projects the six base combat attributes needed when the
// trial replaces ordinary equipment. The CN115 growth table uses the base
// branch for upgrades through level 15 and the chosen branch thereafter.
// Profession.Attributes and the cached town packet must remain unchanged.
func (p Profession) Destiny3Combat(growth, level byte) (map[string]float32, error) {
	if level != 115 {
		return nil, fmt.Errorf("invalid destiny III character level %d", level)
	}
	stats := maps.Clone(p.Attributes)
	for _, part := range []struct{ branch, levels byte }{{0, 14}, {growth, level - 15}} {
		tag := fmt.Sprintf("[growtype %d]", int(part.branch)+1)
		start, end := -1, len(p.Source.Cells)
		for i, token := range p.Source.Cells {
			if token.Type != 3 {
				continue
			}
			if start >= 0 && strings.HasPrefix(strings.ToLower(token.Text), "[growtype ") {
				end = i
				break
			}
			if strings.EqualFold(token.Text, tag) {
				start = i + 1
			}
		}
		if start < 0 {
			return nil, fmt.Errorf("missing destiny III profession %d %s", p.ID, tag)
		}
		for _, name := range []string{"[hp max]", "[mp max]", "[physical attack]", "[physical defense]", "[magical attack]", "[magical defense]"} {
			change := section(p.Source.Cells[start:end], name)
			if stats[name] <= 0 || len(change) != 1 {
				return nil, fmt.Errorf("invalid destiny III profession %d %s %s", p.ID, tag, name)
			}
			increment, err := ordinaryFloatValue(change[0])
			if err != nil || increment <= 0 {
				return nil, fmt.Errorf("invalid destiny III increment for profession %d %s %s", p.ID, tag, name)
			}
			// The wire stores tenths. Round each individual increment before
			// accumulation to avoid floating point drift over 100 levels.
			step := math.Round(increment * 10)
			stats[name] += float32(step * float64(part.levels) / 10)
		}
	}
	return stats, nil
}
