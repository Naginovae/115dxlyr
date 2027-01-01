package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestEquipmentDetail567NativeDisplayFields(t *testing.T) {
	// Real stage51 worn records have c5=3 on normal weapon/armor/oath
	// and cb=100 on support, magic stone and earring. The actual saved
	// Michel imprint ticket is encoded by the real d0 word.
	for _, tc := range []struct {
		name             string
		slot             uint16
		template         uint32
		status, degree   byte
		imprint          uint32
		creature, avatar bool
	}{
		{"weapon", 12, 101040834, 3, 0, 490043407, false, false},
		{"armor", 14, 100051404, 3, 0, 0, false, false},
		{"support", 22, 100346156, 0, 100, 0, false, false},
		{"stone", 23, 100354181, 0, 100, 0, false, false},
		{"earring", 25, 100391142, 0, 100, 0, false, false},
		{"ring", 21, 100323210, 0, 81, 0, false, false},
		{"oath", 38, 100401606, 3, 0, 0, false, false},
		{"oath", 45, 100401606, 3, 0, 0, false, false},
		{"attribute pet", 26, 400991307, 0, 0, 0, true, false},
		{"appearance pet", 33, 100991114, 0, 0, 0, true, false},
		{"avatar", 3, 412500081, 0, 0, 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zero := EquipmentRecord(tc.slot, tc.template, 0)
			row := SpaceRow{Record: zero, LegacyImported: true, TableTypeAtMostEleven: tc.avatar}
			if tc.creature {
				binary.LittleEndian.PutUint32(row.Record[6:10], 1)
				row.CreatureLevel = 27
			}
			before, e := EquipmentDetailSection([]SpaceRow{row})
			if e != nil {
				t.Fatal(e)
			}
			row.Record[197], row.Record[203] = tc.status, tc.degree
			binary.LittleEndian.PutUint32(row.Record[208:212], tc.imprint)
			actual := row.Record
			after, e := EquipmentDetailSection([]SpaceRow{row})
			if e != nil {
				t.Fatal(e)
			}
			if len(before) != len(after) || row.Record != actual {
				t.Fatal("wire length or original raw state changed")
			}
			tail := len(after) - 14 - 85
			before[tail+67], before[tail+76] = tc.status, tc.degree
			binary.LittleEndian.PutUint32(before[tail+81:tail+85], tc.imprint)
			if !bytes.Equal(before, after) {
				t.Fatal("native compact state mapping mismatch")
			}
		})
	}
	invalid := SpaceRow{Record: EquipmentRecord(26, 400991307, 0), CreatureLevel: 27, LegacyImported: true}
	binary.LittleEndian.PutUint32(invalid.Record[6:10], 1)
	invalid.Record[197] = 3
	if _, e := EquipmentDetailSection([]SpaceRow{invalid}); e == nil {
		t.Fatal("pet accepted unsupported status bytes")
	}
}
