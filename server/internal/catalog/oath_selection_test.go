package catalog

import (
	"testing"

	"dnflocal/internal/pvf"
)

func TestOathSelectionParsesOnlyGroupedBigNodes(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: "[" + s + "]"} }
	node := func(v int32, kind string) []pvf.Token {
		return []pvf.Token{tag("oath info"), tag("index"), {Value: v}, tag("type"), {Type: 6, Text: kind}, tag("/oath info")}
	}
	start := []pvf.Token{tag("group"), {Value: 1}, tag("/group"), tag("group"), tag("item index"), {Value: 12}, {Value: 15}, tag("/item index"), tag("oath index"), {Value: 200}}
	start = append(start, node(1, "small")...)
	start = append(start, node(7, "big")...)
	good := append(append(append([]pvf.Token{}, start...), node(2, "big")...), tag("/group"))
	r, err := parseOathSelections(good)
	if err != nil {
		t.Fatal(err)
	}
	if id, initial := r.Group(15); id != 200 || initial != 2 || !r.Allows(12, 7) || r.Allows(12, 1) || r.Allows(200, 2) {
		t.Fatalf("wrong rules %d/%d", id, initial)
	}
	for _, bad := range [][]pvf.Token{start, append(append(start, node(7, "big")...), tag("/group")), append(good, good...)} {
		if _, err := parseOathSelections(bad); err == nil {
			t.Fatal("accepted invalid oath groups")
		}
	}
}
