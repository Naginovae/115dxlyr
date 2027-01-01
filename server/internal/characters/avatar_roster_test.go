package characters

import (
	"encoding/binary"
	"testing"
)

func TestRosterCloneAppearanceKeepsItemAndVisualID(t *testing.T) {
	base, look := uint32(701), uint32(702)
	rows, e := rosterEquipmentRows([]Item{{ID: 1, Space: 3, Slot: 2, Template: base, AvatarLook: &AvatarLook{Instance: 2, Template: look, Slot: 5}}, {ID: 2, Space: 1, Slot: 5, Template: look}})
	if e != nil || len(rows) != 35 || rows[0] != 2 || binary.LittleEndian.Uint32(rows[1:5]) != base || binary.LittleEndian.Uint32(rows[22:26]) != look {
		t.Fatal(e, rows)
	}
}

func TestRosterWeaponReinforcementUsesRealStateWithSkin(t *testing.T) {
	state := make([]byte, 212)
	binary.LittleEndian.PutUint16(state, 12)
	binary.LittleEndian.PutUint32(state[2:], 101040834)
	state[10] = 19
	state[87] = 8
	rows, e := rosterEquipmentRows([]Item{{ID: 105, Space: 3, Slot: 12, Template: 101010975, State: state}})
	if e != nil || len(rows) != 35 || rows[9] != 38 || binary.LittleEndian.Uint32(rows[1:5]) != 101010975 || state[10] != 19 || state[87] != 8 {
		t.Fatal(rows, e)
	}
}
