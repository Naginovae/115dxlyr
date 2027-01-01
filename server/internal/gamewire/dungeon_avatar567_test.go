package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/characters"
)

func TestDungeonVisibleAppearance567(t *testing.T) {
	base, e := UserInfoBasic565(1, "Demo", 0, 0x31, 115)
	if e != nil {
		t.Fatal(e)
	}
	// Same worn/clone source pair seen in the actual failing dungeon packet.
	items := []characters.Item{
		{Space: 3, Slot: 0, Template: 401550201},
		{Space: 3, Slot: 1, Template: 401560132},
		{Space: 3, Slot: 2, Template: 401570103},
		{Space: 3, Slot: 3, Template: 401500167},
		{Space: 3, Slot: 9, Template: 401590491},
		{Space: 3, Slot: 12, Template: 401040095},
		{Space: 3, Slot: 14, Template: 100050240},
		{Space: 3, Slot: 19, Template: 20002},
		{Space: 3, Slot: 27, Template: 400330836},
		{Space: 3, Slot: 49, Template: 12345},
	}
	original, e := AttachActorBasic565Equipment(base, items)
	if e != nil {
		t.Fatal(e)
	}
	at := 195 + int(binary.LittleEndian.Uint32(original[185:189]))
	first := at + 1
	// Seed the already validated PVF look fields as encoded by native mode0.
	binary.LittleEndian.PutUint32(original[first+22:], 101550645)
	binary.LittleEndian.PutUint32(original[first+35+22:], 101560793)
	binary.LittleEndian.PutUint32(original[first+2*35+22:], 401570102)
	before := append([]byte(nil), original...)
	got, e := DungeonVisibleAppearance565(original)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(before, original) {
		t.Fatal("input or stored appearance mutated")
	}
	if got[at] != 7 {
		t.Fatalf("visible count %d", got[at])
	}
	want := map[byte]uint32{0: 101550645, 1: 101560793, 2: 401570102, 3: 401500167, 9: 401590491, 12: 401040095, 27: 400330836}
	for o := at + 1; o < at+1+int(got[at])*35; o += 35 {
		slot := got[o]
		id := binary.LittleEndian.Uint32(got[o+1:])
		if want[slot] != id {
			t.Fatalf("slot %d got %d want %d", slot, id, want[slot])
		}
		if slot <= 8 && binary.LittleEndian.Uint32(got[o+22:]) != 0 {
			t.Fatal("stale clone relation in visual-only model")
		}
		delete(want, slot)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	if !bytes.Equal(got[at+1+int(got[at])*35:], original[at+1+int(original[at])*35:]) {
		t.Fatal("actor tail changed")
	}
}

func TestTownVisibleAppearance567PreservesCloneAndRealWeapon(t *testing.T) {
	base, e := UserInfoBasic565(1, "Demo", 0, 0x31, 115)
	if e != nil {
		t.Fatal(e)
	}
	items := []characters.Item{
		{Space: 3, Slot: 0, Template: 401550201, AvatarLook: &characters.AvatarLook{Template: 101550645}},
		{Space: 3, Slot: 9, Template: 401590491},
		{Space: 3, Slot: 10, Template: 401500535, AvatarLook: &characters.AvatarLook{Template: 401600043}},
		{Space: 3, Slot: 11, Template: 401590114},
		{Space: 3, Slot: 12, Template: 101040834},
		{Space: 3, Slot: 14, Template: 100050240},
		{Space: 3, Slot: 19, Template: 20002},
		{Space: 3, Slot: 27, Template: 400330836},
		{Space: 3, Slot: 49, Template: 100610079},
	}
	src, e := AttachActorBasic565Equipment(base, items)
	if e != nil {
		t.Fatal(e)
	}
	before := append([]byte(nil), src...)
	at := 195 + int(binary.LittleEndian.Uint32(src[185:]))
	got, e := TownVisibleAppearance565(src)
	if e != nil || !bytes.Equal(src, before) {
		t.Fatal("invalid source projection", e)
	}
	if got[at] != 6 {
		t.Fatal("incorrect visible rows", got[at])
	}
	for _, slot := range []byte{0, 9, 10, 11, 12, 27} {
		var orig, vis []byte
		for i := 0; i < int(src[at]); i++ {
			row := src[at+1+i*35 : at+1+(i+1)*35]
			if row[0] == slot {
				orig = row
			}
		}
		for i := 0; i < int(got[at]); i++ {
			row := got[at+1+i*35 : at+1+(i+1)*35]
			if row[0] == slot {
				vis = row
			}
		}
		if len(orig) == 0 || !bytes.Equal(orig, vis) {
			t.Fatal("changed actual visual row", slot)
		}
	}
	if !bytes.Equal(src[at+1+int(src[at])*35:], got[at+1+int(got[at])*35:]) {
		t.Fatal("changed actor tail")
	}
}
