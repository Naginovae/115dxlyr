package gamewire

import (
	"bytes"
	"reflect"
	"testing"
)

func TestDecodeSkillCommandsCNSpace(t *testing.T) {
	// Captured C331 for 魔剑降临 bound to Space.
	body := []byte{1, 0x15, 0, 1, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	got, err := DecodeSkillCommandsCN(body)
	if err != nil {
		t.Fatal(err)
	}
	clear(body)
	if !reflect.DeepEqual(got, map[uint16][]byte{21: {8}}) {
		t.Fatalf("wrong Space command or aliased input: %v", got)
	}
}

func TestDecodeSkillCommandsCNSnapshot(t *testing.T) {
	body := []byte{3, 0x2c, 1, 4, 0, 1, 2, 8, 21, 0, 0, 22, 0, 1, 0}
	got, err := DecodeSkillCommandsCN(body)
	want := map[uint16][]byte{300: {0, 1, 2, 8}, 21: {}, 22: {0}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot = %v, %v", got, err)
	}
	for _, empty := range [][]byte{{0}, make([]byte, 16)} {
		got, err := DecodeSkillCommandsCN(empty)
		if err != nil || len(got) != 0 {
			t.Fatalf("empty snapshot = %v, %v", got, err)
		}
	}
}

func TestDecodeSkillCommandsCNRejectInvalid(t *testing.T) {
	for name, body := range map[string][]byte{
		"missing count":       nil,
		"missing row":         {2, 21, 0, 1, 8},
		"truncated header":    {1, 21, 0},
		"truncated command":   {1, 21, 0, 2, 8},
		"zero skill":          {1, 0, 0, 1, 8},
		"duplicate skill":     {2, 21, 0, 0, 21, 0, 1, 8},
		"nonzero padding":     {1, 21, 0, 1, 8, 0, 1, 0},
		"extra padding block": make([]byte, 17),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := DecodeSkillCommandsCN(body); err == nil || got != nil {
				t.Fatalf("accepted malformed snapshot %x as %v", body, got)
			}
		})
	}
}

func TestSkillInfoWithCommandsCN(t *testing.T) {
	trees := [2][]Skill{{{21, 1, 0}, {300, 2, 1}}, {{21, 3, 4}}}
	points := [2]uint16{3, 4}
	options := [2]SkillOptions{{Points: 2}, {Points: 3}}
	// Only learned rows appear. The same binding follows skill 21 across
	// different slots and levels. A high token requires a multibyte varint.
	commands := map[uint16][]byte{21: {8}, 300: {0, 4, 128}, 40: {6}}
	got, err := SkillInfoWithCommands(115, trees, points, options, commands)
	want := []byte{
		54, 0, 0, 0, 8, 115,
		18, 32, 8, 3, 16, 0,
		26, 8, 8, 0, 16, 21, 24, 1, 32, 8,
		26, 14, 8, 1, 16, 0xac, 2, 24, 2, 32, 0, 32, 4, 32, 0x80, 1,
		32, 2,
		18, 16, 8, 4, 16, 0,
		26, 8, 8, 4, 16, 21, 24, 3, 32, 8,
		32, 3,
	}
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("N19 = %x, %v, want %x", got, err, want)
	}
	legacy := []byte{
		43, 0, 0, 0, 8, 115,
		18, 23, 8, 3, 16, 0,
		26, 6, 8, 0, 16, 21, 24, 1,
		26, 7, 8, 1, 16, 0xac, 2, 24, 2,
		32, 2,
		18, 14, 8, 4, 16, 0,
		26, 6, 8, 4, 16, 21, 24, 3,
		32, 3,
	}
	got, err = SkillInfoWithOptions(115, trees, points, options)
	if err != nil || !bytes.Equal(got, legacy) {
		t.Fatalf("legacy N19 = %x, %v, want %x", got, err, legacy)
	}
	got, err = SkillInfoWithCommands(115, trees, points, options, map[uint16][]byte{21: {}})
	if err != nil || !bytes.Equal(got, legacy) {
		t.Fatalf("unexpected fields for empty or absent command: %x, %v", got, err)
	}
}
