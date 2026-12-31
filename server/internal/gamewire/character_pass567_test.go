package gamewire

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

// Synthetic generic envelopes only. These are not captures of a pass action.
func TestCharacterPass567Envelope(t *testing.T) {
	for _, tc := range []struct {
		op    uint16
		body  []byte
		event uint32
		words []uint32
	}{
		{680, []byte{0x22, 3, 0, 0, 17, 0, 0, 0}, 802, []uint32{17}},
		{681, []byte{0x8a, 10, 0, 0, 1, 0, 0, 0, 255, 255, 255, 255, 0, 0, 0, 0}, 2698, []uint32{1, 0xffffffff, 0}},
	} {
		req, ok := ParseCharacterPass567(tc.op, tc.body)
		if !ok || req.Event != tc.event || !slices.Equal(req.Words, tc.words) {
			t.Fatalf("C%d %+v ok=%t", tc.op, req, ok)
		}
		want := make([]byte, 48)
		if tc.op == 680 {
			want = want[:8]
		}
		want[1] = 8
		copy(want[3:], tc.body[:4])
		if got := CharacterPassReply567(tc.op, req, 8); !bytes.Equal(got, want) {
			t.Fatalf("S%d refusal %x, want %x", tc.op, got, want)
		}
		want = make([]byte, 48)
		want[0] = 1
		copy(want[1:], tc.body)
		if got := CharacterPassReply567(tc.op, req, 0); !bytes.Equal(got, want) {
			t.Fatalf("S%d callback %x, want %x", tc.op, got, want)
		}
	}
}

func TestCharacterPass567RejectsUnrelatedAndMalformed(t *testing.T) {
	b := make([]byte, 80)
	binary.LittleEndian.PutUint32(b, 802)
	for _, tc := range []struct {
		op uint16
		n  int
	}{{680, 0}, {680, 4}, {680, 12}, {681, 8}, {681, 24}, {680, 72}, {681, 80}, {2486, 16}, {17, 16}} {
		if _, ok := ParseCharacterPass567(tc.op, b[:tc.n]); ok {
			t.Fatalf("accepted C%d length=%d", tc.op, tc.n)
		}
	}
	for _, event := range []uint32{0, 878, 2762, 2763, 2966, 4171, 802 + 65536} {
		binary.LittleEndian.PutUint32(b, event)
		for _, op := range []uint16{680, 681} {
			if _, ok := ParseCharacterPass567(op, b[:16]); ok || CharacterPassReply567(op, CharacterPassRequest567{Event: event}, 8) != nil {
				t.Fatalf("handled unrelated event %d", event)
			}
		}
	}
}

func TestCharacterPass567CallbackLimit(t *testing.T) {
	b := make([]byte, 64)
	binary.LittleEndian.PutUint32(b, 2698)
	b[40], b[63] = 9, 1
	req, ok := ParseCharacterPass567(681, b)
	if !ok || len(req.Words) != 15 || req.Words[14] != 1<<24 {
		t.Fatalf("full request %+v", req)
	}
	if CharacterPassReply567(681, req, 0) != nil || len(CharacterPassReply567(681, req, 8)) != 48 {
		t.Fatal("long request must not generate a truncated successful reply")
	}
	req.Words[14] = 0
	got := CharacterPassReply567(681, req, 0)
	if len(got) != 48 || got[41] != 9 || got[45] != 0 {
		t.Fatalf("padded callback %x", got)
	}
}
