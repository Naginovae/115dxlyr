package catalog

import (
	"os"
	"strings"
	"testing"

	"dnflocal/internal/pvf"
)

func TestOathEquipmentCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	lookup, err := NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	g := Gameplay{Source: a.Snapshot()}
	rules, err := lookup.OathSelections()
	if err != nil {
		t.Fatal(err)
	}
	var primers, oaths, selectable int
	for id, path := range lookup.paths {
		if !strings.HasPrefix(path, "equipment/character/common/primer/") && !strings.HasPrefix(path, "equipment/character/common/oath/") {
			continue
		}
		item, ok := lookup.Item(id)
		if !ok || !IsOathEquipment(item) {
			t.Fatalf("unrecognized oath gear %s", path)
		}
		slot := uint16(49)
		if item.Kind == "[primer]" {
			primers++
			slot = 48
		} else {
			oaths++
		}
		if !OathSlotFits(item, slot, 115) {
			t.Fatalf("no valid slot for %s", path)
		}
		if _, err := g.EquipmentFame(id, lookup); err != nil {
			t.Fatal(err)
		}
		if group, initial := rules.Group(id); group != 0 {
			if item.Kind != "[oath]" || !rules.Allows(id, initial) {
				t.Fatalf("invalid oath group %d for %s", group, path)
			}
			selectable++
		}
	}
	if primers == 0 || oaths == 0 || selectable != len(rules.items) {
		t.Fatalf("incomplete coverage: %d primers, %d oaths, %d/%d selectable", primers, oaths, selectable, len(rules.items))
	}
	t.Logf("%d primers, %d oaths, %d selectable", primers, oaths, selectable)
	for _, tc := range []struct {
		id          uint32
		first, last uint16
		fame        uint32
	}{
		{100401596, 38, 48, 1700}, // 214 C19, bag slot 30 to body 38
		{100401643, 46, 48, 2600},
		{100610072, 49, 49, 5015},
		{100313750, 49, 49, 0},
	} {
		item, ok := lookup.Item(tc.id)
		if !ok || !IsOathEquipment(item) {
			t.Fatalf("missing oath item %d", tc.id)
		}
		for slot := uint16(0); slot <= 50; slot++ {
			if OathSlotFits(item, slot, 114) || OathSlotFits(item, slot, 115) != (slot >= tc.first && slot <= tc.last) {
				t.Fatalf("item %d slot %d", tc.id, slot)
			}
		}
		if fame, err := g.EquipmentFame(tc.id, lookup); err != nil || fame != tc.fame {
			t.Fatalf("item %d fame %d, %v", tc.id, fame, err)
		}
	}
}
