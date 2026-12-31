package main

import (
	"bytes"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func skillBatchFixture() (catalog.Profession, [2][]gamewire.Skill) {
	def := func(kind string) catalog.Script {
		return catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[type]"}, {Type: 6, Text: kind}}}
	}
	p := catalog.Profession{SkillDefinitions: map[uint16]catalog.Script{
		101: def("[active]"), 102: def("[active]"), 103: def("[passive]"),
	}}
	return p, [2][]gamewire.Skill{
		{{ID: 101, Level: 3, Slot: 14}, {ID: 102, Level: 5, Slot: 15}, {ID: 103, Level: 1, Slot: 16}},
		{{ID: 101, Level: 2, Slot: 0}},
	}
}

func TestMoveSkillBatchAutoPreset(t *testing.T) {
	p, current := skillBatchFixture()
	// Move into an empty slot, exchange two skills, then take the occupied
	// end into an empty source. Each pair sees the previous pair's result.
	b := []byte{0, 3, 14, 0, 15, 0, 203, 15, 255, 255, 255, 255, 0, 0, 0, 0}
	next, ack, err := moveSkillBatch(p, current, b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ack, []byte{1, 255, 3, 14, 0, 15, 0, 203, 15, 0xb9, 0x0e, 0xd3, 0xc5, 0x33, 0, 0}) {
		t.Fatalf("unexpected auto preset response %x", ack)
	}
	_, want := skillBatchFixture()
	want[0][0].Slot, want[0][1].Slot = 203, 0
	_, original := skillBatchFixture()
	if !reflect.DeepEqual(next, want) || !reflect.DeepEqual(current, original) {
		t.Fatalf("unexpected skills before=%+v after=%+v", current, next)
	}
	// Second page, with enough pairs to cross the first 16-byte block.
	b = []byte{1, 5, 0, 1, 1, 2, 2, 3, 3, 4, 4, 198, 255, 255, 255, 255}
	after, ack, err := moveSkillBatch(p, next, b)
	if err != nil {
		t.Fatal(err)
	}
	want[1][0].Slot = 198
	if !reflect.DeepEqual(after, want) || len(ack) != 32 || ack[0] != 1 || !bytes.Equal(ack[1:13], b[:12]) ||
		!bytes.Equal(ack[13:18], []byte{0xb9, 0x0e, 0xd3, 0xc5, 0x33}) || !bytes.Equal(ack[18:], make([]byte, 14)) {
		t.Fatalf("unexpected secondary page %+v response %x", after, ack)
	}
}

func TestMoveSkillBatchRejectsAtomically(t *testing.T) {
	p, current := skillBatchFixture()
	_, original := skillBatchFixture()
	bad := [][]byte{
		nil, {0, 0, 255, 255, 255, 255}, {2, 1, 14, 0, 255, 255, 255, 255},
		{0, 2, 14, 0, 255, 255, 255, 255}, {0, 1, 14, 0, 255, 255, 255, 0},
		{0, 1, 14, 0, 255, 255, 255, 255, 1},
		append([]byte{0, 1, 14, 0, 255, 255, 255, 255}, make([]byte, 16)...),
	}
	for _, pair := range [][2]byte{{14, 2}, {204, 0}, {0, 255}, {16, 0}, {203, 16}, {16, 13}} {
		bad = append(bad, []byte{0, 2, 14, 0, pair[0], pair[1], 255, 255, 255, 255})
	}
	for _, b := range bad {
		next, ack, err := moveSkillBatch(p, current, b)
		if err == nil || ack != nil || !reflect.DeepEqual(next, original) || !reflect.DeepEqual(current, original) {
			t.Fatalf("invalid batch %x resulted in %+v, ack=%x, err=%v", b, next, ack, err)
		}
	}
}
