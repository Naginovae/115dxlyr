package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/characters"
)

func TestActorBasic567ProfileBeforeIdentity(t *testing.T) {
	for _, items := range [][]characters.Item{nil, {{Space: 3, Slot: 12, Template: 401040095}}} {
		base, err := UserInfoBasic565WithEquipment(214, "剑士", 0, 0x31, 115, items)
		if err != nil {
			t.Fatal(err)
		}
		base, err = WithActorChannel565(base, 2, 33)
		if err != nil {
			t.Fatal(err)
		}
		before := bytes.Clone(base)
		body, err := ActorBasic567(base)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) != 889+35*len(items) || !bytes.Equal(body[:183], before[:183]) ||
			binary.LittleEndian.Uint32(body[183:]) != 0 || binary.LittleEndian.Uint16(body[187:]) != 214 ||
			!bytes.Equal(body[187:], before[183:]) || !bytes.Equal(base, before) {
			t.Fatal("profile extension corrupted identity, appearance or source template")
		}
		if _, err := ActorBasic567(body); err == nil {
			t.Fatal("already expanded body accepted twice")
		}
		body[3] = 0
		if base[3] != 2 {
			t.Fatal("expanded data aliases the old template")
		}
	}
}

func TestActorBasic567RejectsOtherModes(t *testing.T) {
	base, err := UserInfoBasic565(214, "Test", 0, 1, 115)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{nil, base[:184], append([]byte{1}, base[1:]...), append([]byte{2}, base[1:]...)} {
		if _, err := ActorBasic567(b); err == nil {
			t.Fatal("unexpected actor accepted")
		}
	}
}
