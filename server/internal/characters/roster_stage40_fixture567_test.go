package characters

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
)

// Optional private fixture: read the decoded actual roster and a read-only
// export of physical weapon/aura state. No production database is opened.
func TestRosterStage40ActualFixture567(t *testing.T) {
	packet, fixture := os.Getenv("DNF_ROSTER_567_CAPTURE"), os.Getenv("DNF_ROSTER_567_PHYSICAL")
	if packet == "" || fixture == "" {
		t.Skip("external capture and physical fixture not supplied")
	}
	old, e := os.ReadFile(packet)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(fixture)
	if e != nil {
		t.Fatal(e)
	}
	type physical struct {
		ID       int64
		State    []byte
		Aura     bool
		Template uint32
	}
	actual := map[uint16]physical{}
	if e = json.Unmarshal(data, &actual); e != nil {
		t.Fatal(e)
	}
	n := int(binary.LittleEndian.Uint16(old[13:]))
	if n != 71 || len(actual) != n {
		t.Fatal("not the 71 role actual capture")
	}
	roles := make([]Role, 0, n)
	oldRows := map[uint16][][]byte{}
	oldAura := 0
	at := 15
	for k := 0; k < n; k++ {
		slot := binary.LittleEndian.Uint16(old[at:])
		size := int(binary.LittleEndian.Uint32(old[at+2:]))
		name, e := decodeName(old[at+6 : at+6+size])
		if e != nil {
			t.Fatal(e)
		}
		p := at + 6 + size
		a, ok := actual[slot]
		if !ok {
			t.Fatal("role not in physical fixture")
		}
		r := Role{ID: a.ID, Slot: slot, Name: name, Profession: old[p+2], Growth: old[p+3] & 15, Awakening: old[p+3] >> 4, Level: old[p+4]}
		count := int(old[p+7])
		off := p + 8
		for i := 0; i < count; i++ {
			row := old[off : off+35]
			off += 35
			item := Item{Space: 3, Slot: uint16(row[0]), Template: binary.LittleEndian.Uint32(row[1:5])}
			if item.Slot == 12 {
				item.State = a.State
			}
			if v := binary.LittleEndian.Uint32(row[22:26]); v != 0 {
				item.AvatarLook = &AvatarLook{Template: v}
			}
			r.Worn = append(r.Worn, item)
			oldRows[slot] = append(oldRows[slot], row)
		}
		if a.Aura {
			oldAura++
		}
		if rosterHasAura567(r.Worn) != a.Aura {
			t.Fatalf("role %d capture/physical aura mismatch", a.ID)
		}
		if binary.LittleEndian.Uint16(old[off+9+63:]) != 0 {
			t.Fatalf("role %d original gate unexpectedly set", a.ID)
		}
		roles = append(roles, r)
		at = off + 9 + 97
	}
	if at+10 != len(old) {
		t.Fatal("old capture size")
	}
	got, e := ListWithChannelUnlocks567(roles, nil)
	if e != nil {
		t.Fatal(e)
	}
	at = 15
	seenAura, seenWeapon := 0, 0
	for _, r := range roles {
		a := actual[r.Slot]
		size := int(binary.LittleEndian.Uint32(got[at+2:]))
		p := at + 6 + size
		count := int(got[p+7])
		off := p + 8
		if binary.LittleEndian.Uint16(got[at:]) != r.Slot || count != len(oldRows[r.Slot]) {
			t.Fatalf("role %d shifted", r.ID)
		}
		wantReinforce, wantForge := byte(0), byte(0)
		if len(a.State) == 212 && binary.LittleEndian.Uint32(a.State[2:6]) != 0 && binary.LittleEndian.Uint32(a.State[2:6]) != ^uint32(0) {
			wantReinforce = (a.State[10] & 31) << 1
			if a.State[87] <= 8 {
				wantForge = a.State[87]
			}
		}
		for i := 0; i < count; i++ {
			row := got[off : off+35]
			off += 35
			oldRow := oldRows[r.Slot][i]
			if row[0] != oldRow[0] || binary.LittleEndian.Uint32(row[1:5]) != binary.LittleEndian.Uint32(oldRow[1:5]) {
				t.Fatalf("role %d visual model changed", r.ID)
			}
			if row[0] == 12 {
				seenWeapon++
				if row[9] != wantReinforce {
					t.Fatalf("role %d reinforcement=%d want=%d", r.ID, row[9], wantReinforce)
				}
			}
		}
		if got[off+4] != wantForge {
			t.Fatalf("role %d forge=%d want=%d", r.ID, got[off+4], wantForge)
		}
		gate := binary.LittleEndian.Uint16(got[off+9+63:])
		if (gate == 1) != a.Aura || gate > 1 {
			t.Fatalf("role %d aura gate %d", r.ID, gate)
		}
		if gate == 1 {
			seenAura++
		}
		if r.ID <= 3 {
			t.Logf("role %d physical %d reinforcement %d forge %d aura %d", r.ID, a.Template, wantReinforce>>1, wantForge, gate)
		}
		at = off + 9 + 97
	}
	if at+10 != len(got) || seenAura != oldAura || seenWeapon != 71 {
		t.Fatalf("fixture incomplete arms=%d aura=%d/%d", seenWeapon, seenAura, oldAura)
	}
	t.Logf("actual roster %d roles, %d weapons, %d aura gates, all physical visuals verified", n, seenWeapon, seenAura)
}
