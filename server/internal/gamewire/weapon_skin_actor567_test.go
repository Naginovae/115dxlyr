package gamewire

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeWeaponSkinAppearance567(t *testing.T) {
	body, e := UserInfoBasic565(1, "Demo", 0, 0x31, 115)
	if e != nil {
		t.Fatal(e)
	}
	original := append([]byte(nil), body...)
	got, e := WithNativeWeaponSkinAppearance567(body, 1, 101010975)
	if e != nil {
		t.Fatal(e)
	}
	if binary.LittleEndian.Uint32(got[127:131]) != 101010975 || !bytes.Equal(original, body) {
		t.Fatal("skin state not projected immutably")
	}
	if !bytes.Equal(got[:127], body[:127]) || !bytes.Equal(got[131:], body[131:]) {
		t.Fatal("changed unrelated actor bytes")
	}
	out, e := ActorBasic567(got)
	if e != nil || binary.LittleEndian.Uint32(out[127:131]) != 101010975 {
		t.Fatal("wire expansion changed native skin field", e)
	}
	reset, e := WithNativeWeaponSkinAppearance567(got, 1, 0)
	if e != nil || !bytes.Equal(reset, body) {
		t.Fatal("clear did not restore original payload", e)
	}
	for _, alias := range []uint32{690100000, ^uint32(0)} {
		if _, e := WithNativeWeaponSkinAppearance567(body, 1, alias); e == nil {
			t.Fatal("alias or invalid ID accepted", alias)
		}
	}
	if _, e := WithNativeWeaponSkinAppearance567(body, 2, 101010975); e == nil {
		t.Fatal("wrong actor accepted")
	}
}

func TestNativeWeaponSkinAppearance567ActualStage38(t *testing.T) {
	dir := os.Getenv("DNF_STAGE38_FIXTURES")
	if dir == "" {
		t.Skip("actual capture not provided")
	}
	for _, seq := range []string{"000031", "000175", "000183", "000198"} {
		fs, e := filepath.Glob(filepath.Join(dir, "*-send-"+seq+"-kind-0-id-2.bin"))
		if e != nil || len(fs) != 1 {
			t.Fatal(fs, e)
		}
		raw, e := os.ReadFile(fs[0])
		if e != nil {
			t.Fatal(e)
		}
		if binary.LittleEndian.Uint32(raw[127:131]) != 0 {
			t.Fatal("previous capture expected absent native state", seq)
		}
		src := append(append([]byte(nil), raw[:183]...), raw[187:]...)
		fixed, e := WithNativeWeaponSkinAppearance567(src, 1, 101010975)
		if e != nil {
			t.Fatal(e)
		}
		wire, e := ActorBasic567(fixed)
		if e != nil || binary.LittleEndian.Uint32(wire[127:131]) != 101010975 || !bytes.Equal(raw[:127], wire[:127]) || !bytes.Equal(raw[131:], wire[131:]) {
			t.Fatal("actual actor bytes differ beyond true 4-byte skin field", seq, e)
		}
	}
}

func TestNativeWeaponSkinUnarmedStage40(t *testing.T) {
	dir := os.Getenv("DNF_STAGE40_FIXTURES")
	if dir == "" {
		t.Skip("actual unarmed capture not provided")
	}
	fs, e := filepath.Glob(filepath.Join(dir, "*-send-001028-kind-0-id-2.bin"))
	if e != nil || len(fs) != 1 {
		t.Fatal(fs, e)
	}
	raw, e := os.ReadFile(fs[0])
	if e != nil {
		t.Fatal(e)
	}
	if binary.LittleEndian.Uint32(raw[127:131]) != 0 {
		t.Fatal("old capture expected incorrectly cleared native skin")
	}
	src := append(append([]byte(nil), raw[:183]...), raw[187:]...)
	pos := 195 + int(binary.LittleEndian.Uint32(src[185:189]))
	for i := 0; i < int(src[pos]); i++ {
		if src[pos+1+35*i] == 12 {
			t.Fatal("unarmed sample unexpectedly has real weapon")
		}
	}
	fixed, e := WithNativeWeaponSkinAppearance567(src, 1, 101040575)
	if e != nil {
		t.Fatal(e)
	}
	wire, e := ActorBasic567(fixed)
	if e != nil || binary.LittleEndian.Uint32(wire[127:131]) != 101040575 || !bytes.Equal(raw[:127], wire[:127]) || !bytes.Equal(raw[131:], wire[131:]) {
		t.Fatal("unarmed appearance changed more than native skin state", e)
	}
}
