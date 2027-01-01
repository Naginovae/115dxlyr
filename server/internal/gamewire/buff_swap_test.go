package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"testing"
)

func TestBuffSwapNativeWire(t *testing.T) {
	req, e := characters.DecodeBuffSwap([]byte{38, 0, 50, 50, 255, 255, 0, 0})
	if e != nil || req.Skill != 38 || req.Target != 50 || !req.Empty() {
		t.Fatal(req, e)
	}
	b, e := BuffSwapSnapshot(characters.BuffSwapState{Skill: 38, Bindings: []characters.BuffBinding{{Target: 13, Item: characters.Item{Space: 0, Slot: 19}}}})
	if e != nil || len(b) != 16 || !bytes.Equal(b[:8], []byte{38, 0, 1, 1, 13, 0, 19, 0}) {
		t.Fatal(b, e)
	}
	if !bytes.Equal(BuffSwapResult(true), []byte{1, 0, 0, 0, 0, 0, 0, 0}) || !bytes.Equal(BuffSwapResult(false), []byte{0, 19, 0, 0, 0, 0, 0, 0}) {
		t.Fatal("ack mismatch")
	}
}
