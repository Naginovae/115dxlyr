package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/characters"
)

func TestArtifactAvatar567Profile(t *testing.T) {
	// Real 56.7.15 set preceding C1787 requests 138 and 164 (kind 14).
	var worn []characters.Item
	for i, id := range []uint32{401550235, 401560163, 401570127, 401500203, 401510172, 401540172, 401520151, 401530138} {
		worn = append(worn, characters.Item{Space: 3, Slot: uint16(i), Template: id})
	}
	base, err := UserInfoBasic565WithEquipment(3, "214", 0, 0x31, 115, worn)
	if err != nil {
		t.Fatal(err)
	}
	base[137], base[140] = 0x55, 0xaa
	before := bytes.Clone(base)
	for _, pair := range [][2]byte{{1, 14}, {2, 14}, {3, 14}, {1, 0}, {3, 127}, {0, 255}} {
		out, e := WithArtifactAvatar567(base, pair[0], pair[1])
		if e != nil {
			t.Fatal(pair, e)
		}
		want := bytes.Clone(before)
		want[138], want[139] = pair[0], pair[1]
		if !bytes.Equal(before, base) || !bytes.Equal(out, want) {
			t.Fatal("profile corruption", pair)
		}
		expanded, e := ActorBasic567(out)
		if e != nil || expanded[138] != pair[0] || expanded[139] != pair[1] || binary.LittleEndian.Uint16(expanded[187:]) != 3 || !bytes.Equal(expanded[187:], before[183:]) {
			t.Fatal("invalid expanded profile", pair, e)
		}
	}
	for _, pair := range [][2]byte{{0, 0}, {0, 127}, {0, 254}, {1, 128}, {2, 255}, {4, 14}, {255, 255}} {
		if _, e := WithArtifactAvatar567(base, pair[0], pair[1]); e == nil {
			t.Fatal("invalid pair accepted", pair)
		}
	}
	detail, multiple := bytes.Clone(base), bytes.Clone(base)
	detail[0], multiple[1] = 1, 2
	for _, bad := range [][]byte{nil, base[:138], detail, multiple} {
		if _, e := WithArtifactAvatar567(bad, 1, 14); e == nil {
			t.Fatal("bad profile accepted")
		}
	}
	for _, actor := range []uint16{0, 65535} {
		bad := bytes.Clone(base)
		binary.LittleEndian.PutUint16(bad[183:], actor)
		if _, e := WithArtifactAvatar567(bad, 1, 14); e == nil {
			t.Fatal("invalid actor accepted")
		}
	}
}

func TestArtifactAvatar567Requests(t *testing.T) {
	// cn567-31240-24899-19873, C1787 requests 138 and 164. The source
	// handler also accepts form 1, the normal complete outfit.
	for _, want := range []byte{2, 3, 1} {
		body := []byte{0x60, 0xd7, 0x95, 0x99, want, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		original := bytes.Clone(body)
		form, ok := ParseArtifactAvatar567(body)
		if !ok || form != want || !bytes.Equal(body, original) {
			t.Fatal(form, ok)
		}
		for i := 8; i < 16; i++ {
			invalid := bytes.Clone(body)
			invalid[i] = 1
			if _, ok := ParseArtifactAvatar567(invalid); ok {
				t.Fatal("extension accepted", i)
			}
		}
	}
	for _, form := range []uint32{0, 4, 257, 0xffffffff} {
		b := make([]byte, 16)
		binary.LittleEndian.PutUint32(b[4:], form)
		if _, ok := ParseArtifactAvatar567(b); ok {
			t.Fatal("invalid form", form)
		}
	}
	for _, n := range []int{0, 7, 8, 15, 17, 24} {
		b := make([]byte, n)
		if n > 4 {
			b[4] = 2
		}
		if _, ok := ParseArtifactAvatar567(b); ok {
			t.Fatal("invalid size", n)
		}
	}
	expected := make([]byte, 16)
	expected[0] = 1
	if !bytes.Equal(ArtifactAvatarAck567(true), expected) || ArtifactAvatarAck567(false) != nil {
		t.Fatal("incorrect C1787 response")
	}
}
