package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestDisjointCNRealEquipment(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires merged CN script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	eq, err := NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	machine, err := NewCNDisjoint(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ id, cubes, refund uint32 }{
		{100401596, 1, 2}, {100401592, 1, 1}, {101030782, 1, 0}, {100201090, 167, 0},
	} {
		item, ok := eq.Item(test.id)
		if !ok {
			t.Fatal(test.id)
		}
		rows, err := machine.roll(item, nil, true, func(n int) int { return n - 1 })
		if err != nil {
			t.Fatal(test.id, err)
		}
		if len(rows) == 0 || rows[0] != (DisjointReward{3037, test.cubes}) {
			t.Fatalf("%d: %+v", test.id, rows)
		}
		var got uint32
		for _, row := range rows {
			if row.Template == 10415190 {
				got += row.Count
			}
		}
		if got != test.refund {
			t.Fatal(test.id, rows)
		}
		if test.refund != 0 {
			for _, flag := range []byte{0x10, 0x80} {
				state := make([]byte, 212)
				state[123] = flag
				if recycled, err := machine.Roll(item, state, true); err != nil || len(recycled) != 0 {
					t.Fatal("journal-only or recycled crystal received ordinary materials", flag, recycled, err)
				}
			}
			for _, r := range rows {
				if r.Template >= 10361512 && r.Template <= 10361516 {
					t.Fatal("excluded crystal yielded soul", rows)
				}
			}
			rows, err = machine.Roll(item, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				if r.Template == 10415190 {
					t.Fatal("non-registration NPC paid journal reward")
				}
			}
		}
	}
}
