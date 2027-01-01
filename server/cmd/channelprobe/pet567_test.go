package main

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestPet567RequestShapes(t *testing.T) {
	b := make([]byte, 16)
	b[0] = 7
	binary.LittleEndian.PutUint16(b[1:], 319)
	if got, e := petHatchRequest567(b); e != nil || got != 319 {
		t.Fatal(got, e)
	}
	b[15] = 1
	if _, e := petHatchRequest567(b); e == nil {
		t.Fatal("tail")
	}
	n := make([]byte, 16)
	binary.LittleEndian.PutUint16(n, 377)
	n[2] = 7
	binary.LittleEndian.PutUint32(n[3:], 3)
	copy(n[7:], []byte("pet"))
	if slot, name, e := petRenameRequest567(n); e != nil || slot != 377 || string(name) != "pet" {
		t.Fatal(slot, name, e)
	}
	n[3] = 20
	if _, _, e := petRenameRequest567(n); e == nil {
		t.Fatal("name length")
	}
	f := make([]byte, 16)
	binary.LittleEndian.PutUint16(f, 376)
	f[2] = 7
	binary.LittleEndian.PutUint32(f[7:], characters.PetFood567)
	if slot, ok := petFeedRequest567(f); !ok || slot != 376 {
		t.Fatal(slot, ok)
	}
	if out := petFeedReply567(f, true); len(out) != 32 || out[0] != 1 || out[3] != 7 {
		t.Fatal(out)
	}
}
