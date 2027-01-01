package characters

import (
	"encoding/binary"
	"testing"
)

func TestRosterAuraVisual567NativeGate(t *testing.T) {
	for _, tc := range []struct {
		name string
		worn []Item
		want uint16
	}{
		{"primary", []Item{{Space: 3, Slot: 9, Template: 401590491}}, 1},
		{"appearance", []Item{{Space: 3, Slot: 11, Template: 401590114}}, 1},
		{"both", []Item{{Space: 3, Slot: 9, Template: 401590491}, {Space: 3, Slot: 11, Template: 401590114}}, 1},
		{"ordinary bag only", []Item{{Space: 1, Slot: 9, Template: 401590491}}, 0},
		{"no aura", []Item{{Space: 3, Slot: 10, Template: 401500001}}, 0},
		{"empty", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			roles := []Role{{ID: 1, Name: "Demo", Level: 115, StandSlot: 2, Fame: 126104, DisplayEffectKnown567: true, DisplayEffect567: 3, Worn: tc.worn}, {ID: 2, Slot: 1, Name: "Next", Level: 115}}
			for _, cn567 := range []bool{false, true} {
				b, e := listWithChannelUnlocks(roles, nil, cn567)
				if e != nil {
					t.Fatal(e)
				}
				pos := 15 + 2 + 4 + len(roles[0].Name) + 7
				count := int(b[pos])
				suffix := pos + 1 + 35*count + 9
				want := uint16(0)
				if cn567 {
					want = tc.want
				}
				if got := binary.LittleEndian.Uint16(b[suffix+63 : suffix+65]); got != want {
					t.Fatalf("cn567=%v gate=%d want=%d", cn567, got, want)
				}
				if got := binary.LittleEndian.Uint32(b[suffix+68 : suffix+72]); got != 126104 {
					t.Fatal("fame shifted")
				}
				if b[suffix+65] != 2 {
					t.Fatal("standing slot shifted")
				}
				next := suffix + 93
				if cn567 {
					next += 4
				}
				if binary.LittleEndian.Uint16(b[next:]) != 1 {
					t.Fatal("next role shifted")
				}
				nextCount := next + 2 + 4 + len(roles[1].Name) + 7
				nextSuffix := nextCount + 1 + 35*int(b[nextCount]) + 9
				if binary.LittleEndian.Uint16(b[nextSuffix+63:nextSuffix+65]) != 0 {
					t.Fatal("aura gate leaked")
				}
			}
		})
	}
}

func TestRosterMigratedPhysicalWeaponStaleAddress567(t *testing.T) {
	for _, level := range []byte{0, 8} {
		state := make([]byte, 212)
		binary.LittleEndian.PutUint16(state, 9)
		binary.LittleEndian.PutUint32(state[2:], 101040834)
		state[10] = 15
		state[87] = level
		r := Role{ID: 1, Name: "Demo", Level: 115, Worn: []Item{{Space: 3, Slot: 12, Template: 101010975, State: state}}}
		b, e := ListWithChannelUnlocks567([]Role{r}, nil)
		if e != nil {
			t.Fatal(e)
		}
		pos := 15 + 2 + 4 + len(r.Name) + 7
		row := b[pos+1 : pos+1+35]
		tail := pos + 1 + 35
		if row[0] != 12 || binary.LittleEndian.Uint32(row[1:5]) != 101010975 || row[9] != 30 || b[tail+4] != level {
			t.Fatal("migration address dropped physical enhancement or skin")
		}
		if binary.LittleEndian.Uint16(state) != 9 || state[10] != 15 || state[87] != level {
			t.Fatal("physical state mutated")
		}
	}
}
