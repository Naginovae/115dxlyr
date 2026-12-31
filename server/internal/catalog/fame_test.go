package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestBaseFame(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cells   []pvf.Token
		want    uint32
		invalid bool
	}{
		{"absent", []pvf.Token{tag("[value]"), num(432)}, 0, false},
		{"ordinary", []pvf.Token{tag("[fame value]"), num(1), tag("[price]"), num(600)}, 1, false},
		{"signed adjustment", []pvf.Token{tag("[fame value]"), num(32), tag("[add fame value]"), num(-5)}, 27, false},
		{"clamp", []pvf.Token{tag("[fame value]"), num(32), tag("[add fame value]"), num(-78)}, 0, false},
		{"unique fallback", []pvf.Token{tag("[unique option fame value]"), num(307), tag("[add fame value]"), num(20)}, 327, false},
		{"excluded", []pvf.Token{tag("[fame value exclusion]"), tag("[add fame value]"), num(300)}, 0, false},
		{"direct has priority", []pvf.Token{tag("[fame table]"), str("title"), num(5), tag("[fame value]"), num(32), tag("[add fame value]"), num(9)}, 41, false},
		{"missing reference", []pvf.Token{tag("[fame table]"), str("title"), num(5)}, 0, true},
		{"larger", []pvf.Token{tag("[fame value]"), num(14500)}, 14500, false},
		{"no option double count", []pvf.Token{tag("[unique option fame value]"), num(301), tag("[fame value]"), num(7)}, 7, false},
		{"level specific", []pvf.Token{
			tag("[level section ability]"), num(1), tag("[fame value]"), num(11), tag("[/level section ability]"),
			tag("[level section ability]"), num(10), tag("[fame value]"), num(18), tag("[/level section ability]"),
		}, 0, false},
		{"missing value", []pvf.Token{tag("[fame value]")}, 0, true},
		{"negative", []pvf.Token{tag("[fame value]"), num(-1)}, 0, true},
		{"wrong type", []pvf.Token{tag("[fame value]"), str("1")}, 0, true},
		{"multiple numbers", []pvf.Token{tag("[fame value]"), num(2), num(3)}, 0, true},
		{"duplicate", []pvf.Token{tag("[fame value]"), num(1), tag("[fame value]"), num(2)}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BaseFame(Script{Cells: tc.cells})
			if got != tc.want || (err != nil) != tc.invalid {
				t.Fatalf("fame=%d err=%v", got, err)
			}
		})
	}
}

func TestEquipmentFameFromGameplay(t *testing.T) {
	s := Script{Cells: []pvf.Token{tag("[fame value]"), num(7)}}
	g := Gameplay{Items: map[uint32]Item{1: {Source: s}, 2: {Stackable: true, Source: s}}}
	if got, err := g.EquipmentFame(1, nil); err != nil || got != 7 {
		t.Fatalf("retained equipment: %d %v", got, err)
	}
	if got, err := g.EquipmentFame(2, nil); err != nil || got != 0 {
		t.Fatalf("stackable: %d %v", got, err)
	}
	if _, err := g.EquipmentFame(3, nil); err == nil {
		t.Fatal("unknown equipment accepted")
	}
}

func TestCNEquipmentFame(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if filename == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to a merged CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	lookup, err := NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	g := Gameplay{Source: a.Snapshot()}
	for _, tc := range []struct {
		name      string
		templates []uint32
		total     uint32
	}{
		{"initial", []uint32{101030782, 400070174, 400170168, 400120169, 400270172, 400220168}, 6},
		{"quest 3145", []uint32{101030473, 400070177, 400170171, 400120172, 400270175, 400220171}, 19},
		{"title table only", []uint32{100330003}, 397},
		{"test title", []uint32{100331747}, 120732},
		{"title and ordinary gear", []uint32{101030473, 400070177, 400170171, 400120172, 400270175, 400220171, 20002, 22002, 24002, 100331747}, 120760},
	} {
		var total uint32
		for _, id := range tc.templates {
			v, err := g.EquipmentFame(id, lookup)
			if err != nil || v == 0 {
				t.Fatalf("equipment %d: %d %v", id, v, err)
			}
			total += v
		}
		if total != tc.total {
			t.Fatalf("%s: expected %d fame, got %d", tc.name, tc.total, total)
		}
		t.Logf("%s: %d equipped items, %d base fame", tc.name, len(tc.templates), total)
	}
	g.Source.Checksum = "mismatched"
	if _, err := g.EquipmentFame(400070174, lookup); err == nil {
		t.Fatal("accepted equipment from another archive")
	}
}
