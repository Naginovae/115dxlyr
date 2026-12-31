package catalog

import (
	"dnflocal/internal/pvf"
	"testing"
)

func TestWeightedBoxRejectsMultipleGroupsAndUnknownMode(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	num := func(n int32) pvf.Token { return pvf.Token{Type: 0, Value: n} }
	s := Script{Cells: []pvf.Token{tag("[stackable type]"), {Type: 6, Text: "[booster]"}, num(0), tag("[booster info]"), tag("[etc]"), num(1), num(1000), num(10000), num(2), tag("[/etc]"), tag("[/booster info]")}}
	r, e := ParseWeightedBox(1, s)
	if e != nil || len(r.Booster) != 1 || r.Booster[0].Count != 2 {
		t.Fatal(r, e)
	}
	s.Cells[5] = num(2)
	if _, e = ParseWeightedBox(1, s); e == nil {
		t.Fatal("unresolved mode accepted")
	}
	s.Cells[5] = num(1)
	s.Cells = append(s.Cells[:10], tag("[equipment]"), num(1), num(10), num(10000), num(1), tag("[/equipment]"), tag("[/booster info]"))
	if _, e = ParseWeightedBox(1, s); e == nil {
		t.Fatal("partial reward group accepted")
	}
}

func TestStoreBoosterIndependentPoolValidation(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	n := func(v int32) pvf.Token { return pvf.Token{Value: v} }
	cells := []pvf.Token{
		tag("[stackable type]"), {Type: 6, Text: "[booster]"}, n(0),
		tag("[usable job]"), {Type: 6, Text: "[all]"}, tag("[/usable job]"),
		tag("[booster info]"),
		tag("[etc]"), n(1), n(100), n(1), n(2), tag("[/etc]"),
		tag("[cera]"), n(1), n(44), n(1000), n(3), tag("[/cera]"),
		tag("[/booster info]"),
	}
	groups, err := StoreBoosterGroups(Script{Cells: cells})
	if err != nil || len(groups) != 2 || len(groups[0]) != 1 || len(groups[1]) != 1 ||
		groups[0][0].Count != 2 || groups[1][0].Template != 44 || groups[1][0].Count != 3 {
		t.Fatalf("mixed rewards: %+v %v", groups, err)
	}
	for i, cell := range map[int]pvf.Token{
		4: {Type: 6, Text: "[fighter]"}, 8: n(2), 10: n(-1), 13: tag("[equipment]"), 15: n(0), 17: n(0), 18: tag("[/etc]"), 19: tag("[need material]"),
	} {
		bad := append([]pvf.Token(nil), cells...)
		bad[i] = cell
		if _, err := StoreBoosterGroups(Script{Cells: bad}); err == nil {
			t.Fatalf("accepted malformed group at %d", i)
		}
	}
	for _, extra := range [][]pvf.Token{cells[6:], {tag("[need material]"), n(2), n(5)}, {tag("[buy opened booster]")}} {
		if _, err := StoreBoosterGroups(Script{Cells: append(cells, extra...)}); err == nil {
			t.Fatalf("accepted extra group or condition %v", extra)
		}
	}
}
