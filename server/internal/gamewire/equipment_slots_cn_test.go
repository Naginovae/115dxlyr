package gamewire

import (
	"bytes"
	"testing"
)

func TestEquipmentSlotFlagsCNEntryAndRefresh(t *testing.T) {
	base, err := UserInfoAddition565(2, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if err != nil {
		t.Fatal(err)
	}
	if err := SetActorDetailEquipmentSlots565(base[:359], 19); err == nil {
		t.Fatal("truncated actor detail accepted")
	}
	rows := []SpaceRow{
		{Record: EquipmentRecord(12, 101031211, 48)},
		{Record: EquipmentRecord(22, 100341663, 0)},
		{Record: EquipmentRecord(23, 100350730, 0)},
		{Record: EquipmentRecord(25, 100390006, 0)},
	}
	if err := SetActorDetailEquipmentSlots565(base, 19); err != nil {
		t.Fatal(err)
	}
	expanded, err := RefreshActorDetail565(base, 2, 123, rows)
	if err != nil || expanded[20] != 1 || expanded[358] != 3 || expanded[359] != 4 {
		t.Fatalf("entry flags lost after equipment refresh: %v", err)
	}
	for _, body := range [][]byte{base, expanded} {
		for _, tc := range []struct{ flags, earring, extra, creatureAppearance byte }{
			{0, 0, 0, 0}, {1, 0, 1, 0}, {2, 0, 2, 0}, {3, 0, 3, 0},
			{16, 1, 0, 0}, {19, 1, 3, 0}, {32, 0, 0, 1}, {51, 1, 3, 1}, {0xff, 1, 3, 1},
		} {
			want := bytes.Clone(body)
			want[19] = (tc.flags & 8) >> 3
			want[20], want[358], want[21] = tc.earring, tc.extra, tc.creatureAppearance
			if err := SetActorDetailEquipmentSlots565(body, tc.flags); err != nil || !bytes.Equal(body, want) {
				t.Fatalf("incorrect equipment slot projection for %02x: %v", tc.flags, err)
			}
		}
	}
}
