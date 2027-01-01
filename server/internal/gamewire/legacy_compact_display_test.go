package gamewire

import (
	"bytes"
	"testing"
)

func TestMigratedCompactDisplayKeepsAllAvatarRowsAndRawState(t *testing.T) {
	cases := []struct {
		slot   uint16
		fields []int
	}{{12, []int{197, 208, 209, 210, 211}}, {21, []int{154, 155, 203}}, {14, []int{197}}, {22, []int{203}}, {38, []int{197}}}
	for _, tc := range cases {
		plain := EquipmentRecord(tc.slot, 101011322, 48)
		raw := plain
		for _, i := range tc.fields {
			raw[i] = 1
		}
		avatar := SpaceRow{Record: EquipmentRecord(3, 412500081, 0), TableTypeAtMostEleven: true}
		base, e := EquipmentDetailSection([]SpaceRow{avatar, {Record: plain}})
		if e != nil {
			t.Fatal(e)
		}
		rows := []SpaceRow{avatar, {Record: raw, LegacyImported: true}}
		got, e := EquipmentDetailSection(rows)
		if e != nil {
			t.Fatalf("slot %d: %v", tc.slot, e)
		}
		// Final normal gear row follows the 142-byte avatar; the
		// compact tail is 85 bytes followed by the 14-byte section tail.
		start := len(base) - 14 - 85
		base[start+67] = raw[197]
		base[start+76] = raw[203]
		copy(base[start+81:start+85], raw[208:212])
		if !bytes.Equal(got, base) {
			t.Fatalf("slot %d projected unsupported or incorrect field", tc.slot)
		}
		if rows[1].Record != raw || !bytes.Contains(SpaceItemUpdate(3, rows), raw[:]) {
			t.Fatal("raw state changed")
		}
		rows[1].LegacyImported = false
		if _, e = EquipmentDetailSection(rows); e == nil {
			t.Fatal("untrusted legacy field accepted")
		}
		rows[1].LegacyImported = true
		rows[1].Record[13] = 1
		if _, e = EquipmentDetailSection(rows); e == nil {
			t.Fatal("unknown field accepted")
		}
	}
}
