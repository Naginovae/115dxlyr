package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"testing"
)

func TestOathReinforceWire567(t *testing.T) {
	u := make([]byte, 16)
	u[0] = 9
	u[1] = 2
	if l, g, e := DecodeOathUpgrade567(u); e != nil || l != 9 || g != 2 {
		t.Fatal(l, g, e)
	}
	for i := 0; i < 16; i++ {
		if _, _, e := DecodeOathUpgrade567(u[:i]); e == nil {
			t.Fatal("short upgrade", i)
		}
	}
	bad := append([]byte(nil), u...)
	bad[15] = 1
	if _, _, e := DecodeOathUpgrade567(bad); e == nil {
		t.Fatal("bad padding")
	}
	if l, o, e := DecodeOathOption567([]byte{9, 2, 0, 0}); e != nil || l != 9 || o != 2 {
		t.Fatal(l, o, e)
	}
	if _, _, e := DecodeOathOption567([]byte{9, 3, 0, 0}); e == nil {
		t.Fatal("bad option")
	}
	result := OathUpgradeResult567(2417, true, 9, 0)
	if result.ID != 2417 || result.Kind != 1 || !bytes.Equal(result.Body, append([]byte{1, 9}, make([]byte, 14)...)) {
		t.Fatal("bad upgrade ack")
	}
	if result = OathUpgradeResult567(2418, true, 9, 2); !bytes.Equal(result.Body, append([]byte{1, 9, 2}, make([]byte, 13)...)) {
		t.Fatal("bad option result")
	}
	if result = OathUpgradeResult567(2417, false, 0, 0); !bytes.Equal(result.Body, append([]byte{0, 1}, make([]byte, 14)...)) {
		t.Fatal("bad refusal")
	}
	state := characters.OathReinforceState567{Level: 9, Choices: [9]byte{0, 1, 2, 0, 1, 2, 0, 1, 2}}
	snap := OathReinforceSnapshot567(3, state)
	want := []byte{3, 0, 0, 0, 9, 0, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0}
	if snap.ID != 2833 || snap.Kind != 0 || !bytes.Equal(snap.Body, want) {
		t.Fatal("native 11-byte state", snap.Body)
	}
	actor, e := UserInfoAddition565(10, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if e != nil {
		t.Fatal(e)
	}
	before := bytes.Clone(actor)
	if e = SetActorDetailOathReinforce567(actor, 3, state); e != nil {
		t.Fatal(e)
	}
	copy(before[242:257], want[:15])
	if !bytes.Equal(actor, before) {
		t.Fatal("actor state modified unrelated data")
	}
	if e = SetActorDetailOathReinforce567(actor, 0, state); e != nil || !bytes.Equal(actor[242:257], make([]byte, 15)) {
		t.Fatal("unequipped oath should not project choices", e)
	}
}
