package characters

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// Source-faithful old C# visual slots only, checked through the actual
// 56.7 roster entry encoder. Aura slots 9/11 and real reinforcement survive;
// nonvisual weapon enhancement state stays in actual detail, never fabricated.
func TestRosterVisual567KeepsAurasAndPhysicalEnhancement(t *testing.T) {
	state := make([]byte, 212)
	binary.LittleEndian.PutUint16(state, 12)
	binary.LittleEndian.PutUint32(state[2:], 101040834)
	state[10] = 19
	state[87] = 8
	items := []Item{}
	for i := uint16(0); i < 42; i++ {
		items = append(items, Item{ID: int64(i + 1), Space: 3, Slot: i, Template: uint32(400000000) + uint32(i)})
	}
	items[9].Template = 401590491
	items[11].Template = 401590114
	items[12].Template = 101010975
	items[12].State = state
	items[3].AvatarLook = &AvatarLook{Instance: 88, Template: 101500824, Slot: 9}
	items = append(items, Item{Space: 1, Slot: 9, Template: 101590070})
	for _, job := range []byte{0, 12} {
		role := Role{ID: 1, Slot: 0, Name: "Demo", Profession: job, Level: 115, StandSlot: 1, Fame: 126104, Worn: items}
		body, e := ListWithChannelUnlocks567([]Role{role}, nil)
		if e != nil {
			t.Fatal(e)
		}
		pos := 15 + 2 + 4 + len(role.Name) + 7
		count := int(body[pos])
		want := []uint16{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}
		if job == 12 {
			want = append(want, 24)
		}
		want = append(want, 27, 28, 29, 30, 31)
		got := []uint16{}
		for i := 0; i < count; i++ {
			row := body[pos+1+i*35 : pos+1+(i+1)*35]
			slot := uint16(row[0])
			got = append(got, slot)
			switch slot {
			case 3:
				if binary.LittleEndian.Uint32(row[22:26]) != 101500824 {
					t.Fatal("clone source lost")
				}
			case 9:
				if binary.LittleEndian.Uint32(row[1:5]) != 401590491 {
					t.Fatal("primary aura lost")
				}
			case 11:
				if binary.LittleEndian.Uint32(row[1:5]) != 401590114 {
					t.Fatal("secondary aura lost")
				}
			case 12:
				if binary.LittleEndian.Uint32(row[1:5]) != 101010975 || row[9] != 38 || row[10] != 0 || row[11] != 0 {
					t.Fatal("weapon skin/actual +19 lost or unsupported forge flags invented")
				}
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("profession %d visual slots=%v, want %v", job, got, want)
		}
		tail := pos + 1 + 35*count + 9
		if binary.LittleEndian.Uint32(body[tail+68:tail+72]) != 126104 || len(body) != tail+97+10 {
			t.Fatal("roster fame/tail misaligned")
		}
	}
	if len(items) != 43 || items[14].Slot != 14 || items[12].State[10] != 19 || items[12].State[87] != 8 {
		t.Fatal("source worn state modified")
	}
}
