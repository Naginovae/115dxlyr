package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestOathActorDetail565(t *testing.T) {
	base, err := UserInfoAddition565(10, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if err != nil {
		t.Fatal(err)
	}
	if err = SetActorDetailOath565(base[:257], 3); err == nil {
		t.Fatal("truncated actor detail accepted")
	}
	before := bytes.Clone(base)
	if err = SetActorDetailOath565(base, 3); err != nil {
		t.Fatal(err)
	}
	before[242] = 3
	if !bytes.Equal(before, base) {
		t.Fatal("actor changed outside of oath state")
	}
	rows := []SpaceRow{{Record: EquipmentRecord(49, 100610072, 0)}}
	body, err := RefreshActorDetail565(base, 10, 1200, rows)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(body[242:]) != 3 {
		t.Fatal("equipment refresh lost oath node")
	}
	body[256] = 4
	if err = SetActorDetailOath565(body, 0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body[242:257], make([]byte, 15)) || binary.LittleEndian.Uint16(body[257:]) != 10 {
		t.Fatal("unequip did not clear exact oath area")
	}
}

func TestOathSelectionRequestExtent(t *testing.T) {
	p := append([]byte{74}, binary.LittleEndian.AppendUint32(nil, 100610072)...)
	p = binary.LittleEndian.AppendUint32(p, 3)
	p = append(p, make([]byte, 8)...)
	for n := 0; n <= len(p); n++ {
		r, err := DecodeOathSelection(p[:n])
		if n == 9 || n == 16 {
			if err != nil || r.Item != 100610072 || r.Choice != 3 {
				t.Fatalf("request %d = %+v, %v", n, r, err)
			}
		} else if err == nil {
			t.Fatalf("bad length %d", n)
		}
	}
}
