package catalog

import (
	"testing"

	"dnflocal/internal/pvf"
)

func TestOathSeason567Gate(t *testing.T) {
	cells := []pvf.Token{
		{Type: 3, Text: "[season id]"}, {Value: 1},
		{Type: 3, Text: "[require minimum level]"}, {Value: 115},
		{Type: 3, Text: "[exp level chart]"}, {Type: 3, Text: "[level]"}, {Value: 1},
		{Type: 3, Text: "[acc exp]"}, {Value: 4999}, {Type: 3, Text: "[/level]"}, {Type: 3, Text: "[/exp level chart]"},
	}
	s, err := parseOathSeason567(cells)
	if err != nil || s.InitialLevel(114) != 0 || s.InitialLevel(115) != 1 || (OathSeason567{}).InitialLevel(115) != 0 {
		t.Fatalf("season entry %v %v", s, err)
	}
	for _, pos := range []int{1, 3, 6, 7, 8, 9, 10} {
		broken := append([]pvf.Token(nil), cells...)
		broken[pos] = pvf.Token{Value: -1}
		if _, err := parseOathSeason567(broken); err == nil {
			t.Fatalf("accepted malformed token %d", pos)
		}
	}
}
