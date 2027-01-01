package characters

import (
	"encoding/binary"
	"testing"
)

func TestRosterForgeVisual567UsesPhysicalWeaponOnly(t *testing.T) {
	state := func(slot uint16, id uint32, level byte) []byte {
		v := make([]byte, 212)
		binary.LittleEndian.PutUint16(v, slot)
		binary.LittleEndian.PutUint32(v[2:], id)
		v[10] = 19
		v[87] = level
		return v
	}
	for _, tc := range []struct {
		name  string
		items []Item
		want  byte
	}{
		{"physical with projected skin", []Item{{Space: 3, Slot: 12, Template: 101010975, State: state(12, 101040834, 8)}}, 8},
		{"physical +4", []Item{{Space: 3, Slot: 12, Template: 101040834, State: state(12, 101040834, 4)}}, 4},
		{"avatar only", []Item{{Space: 3, Slot: 10, Template: 101010975, State: state(10, 101010975, 8)}}, 0},
		{"bag item only", []Item{{Space: 1, Slot: 12, Template: 101010975, State: state(12, 101010975, 8)}}, 0},
		{"migrated raw slot9", []Item{{Space: 3, Slot: 12, Template: 101010975, State: state(9, 101040834, 8)}}, 8},
		{"authoritative wrong slot", []Item{{Space: 3, Slot: 10, Template: 101010975, State: state(12, 101040834, 8)}}, 0},
		{"missing template", []Item{{Space: 3, Slot: 12, Template: 101010975, State: state(12, 0, 8)}}, 0},
		{"invalid level", []Item{{Space: 3, Slot: 12, Template: 101010975, State: state(12, 101040834, 9)}}, 0},
		{"short raw state", []Item{{Space: 3, Slot: 12, Template: 101010975, State: []byte{12}}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			role := Role{ID: 1, Name: "Demo", Level: 115, Worn: tc.items}
			for _, cn567 := range []bool{false, true} {
				b, e := listWithChannelUnlocks([]Role{role, {ID: 2, Name: "Next", Slot: 1, Level: 2}}, nil, cn567)
				if e != nil {
					t.Fatal(e)
				}
				pos := 15 + 2 + 4 + len(role.Name) + 7
				count := int(b[pos])
				tail := pos + 1 + 35*count
				want := byte(0)
				if cn567 {
					want = tc.want
				}
				if b[tail+4] != want {
					t.Fatalf("cn567=%v forge=%d want=%d", cn567, b[tail+4], want)
				}
				for _, off := range []int{0, 1, 2, 3, 5, 6, 7, 8} {
					if b[tail+off] != 0 {
						t.Fatalf("neighbor %d changed", off)
					}
				}
				next := tail + 9 + 93
				if cn567 {
					next += 4
				}
				if binary.LittleEndian.Uint16(b[next:]) != 1 {
					t.Fatal("next role shifted")
				}
				nextCount := next + 2 + 4 + len("Next") + 7
				if b[nextCount] != 0 || b[nextCount+1+4] != 0 {
					t.Fatal("forge leaked to next role")
				}
			}
		})
	}
}
