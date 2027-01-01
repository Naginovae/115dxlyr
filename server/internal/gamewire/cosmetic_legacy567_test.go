package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestExplorerCosmeticField567(t *testing.T) {
	b, e := UserInfoBasic565(1, "Fixture", 0, 0, 115)
	if e != nil {
		t.Fatal(e)
	}
	name := []byte{0xb8, 0xb2, 0xb8, 0xb2, 'x'}
	after, e := WithExplorerName567(b, name)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(after[44:49], name) || !bytes.Equal(after[:44], b[:44]) || !bytes.Equal(after[60:], b[60:]) || !bytes.Equal(b[44:60], make([]byte, 16)) {
		t.Fatal("explorer name overwrote other state")
	}
	wire, e := ActorBasic567(after)
	if e != nil || !bytes.Equal(wire[44:49], name) {
		t.Fatal("567 shifted explorer field", e)
	}
	long := append(bytes.Repeat([]byte{'a'}, 15), 0xb8, 0xb2)
	after, e = WithExplorerName567(b, long)
	if e != nil || after[59] != 0 {
		t.Fatal("split GBK character")
	}
	if _, e = WithExplorerName567(b, []byte{0x81, 0x20}); e == nil {
		t.Fatal("invalid GBK")
	}
	for v, w := range []byte{0x81, 0x83, 0xa1, 0xc1} {
		n, e := DisplayEffectNotice567(1, byte(v))
		if e != nil || len(n) != 8 || n[2] != w {
			t.Fatal("effect packet mismatch", v, e)
		}
	}
	n := TitleAnimationReply567(123)
	if len(n) != 8 || n[0] != 1 || binary.LittleEndian.Uint32(n[1:5]) != 123 {
		t.Fatal("title packet mismatch")
	}
}

func TestNameDecorationTail567(t *testing.T) {
	base, e := UserInfoBasic565(1, "Fixture", 0, 0, 115)
	if e != nil {
		t.Fatal(e)
	}
	row := EquipmentRecord(30, 2681313, 0)
	b, e := AttachActorBasic565Equipment(base, []characters.Item{{ID: 1, Space: 3, Slot: 30, Template: 2681313, State: row[:]}})
	if e != nil {
		t.Fatal(e)
	}
	pos := 195 + int(binary.LittleEndian.Uint32(b[185:189]))
	tail := b[pos+1+35*int(b[pos]):]
	if binary.LittleEndian.Uint32(tail[9:13]) != 2681313 || binary.LittleEndian.Uint32(tail[13:17]) != 0 {
		t.Fatal("wrong name decoration entity")
	}
	if binary.LittleEndian.Uint32(row[2:6]) != 2681313 {
		t.Fatal("raw equipment changed")
	}
}
