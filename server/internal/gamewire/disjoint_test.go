package gamewire

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"testing"

	"dnflocal/internal/characters"
)

func TestCurrentDisjointCaptureAndSuccessShape(t *testing.T) {
	captured := []byte{0, 255, 255, 61, 1, 0, 0, 1, 9, 0, 0, 0, 0, 0, 0, 0}
	r, e := DecodeDisjointRequest(captured)
	if e != nil || r.ToolSpace != 0 || r.ToolSlot != 65535 || r.Context != 317 || len(r.SourceSlots) != 1 || r.SourceSlots[0] != 9 {
		t.Fatalf("request=%+v err=%v", r, e)
	}
	b := DisjointSuccess(r, 65, 3037, 3)
	if len(b) != 18 || b[0] != 1 || b[1] != 1 || binary.LittleEndian.Uint16(b[2:]) != 9 || b[4] != 0 || binary.LittleEndian.Uint16(b[5:]) != 65535 || b[7] != 1 || binary.LittleEndian.Uint16(b[8:]) != 65 || binary.LittleEndian.Uint32(b[10:]) != 3037 || binary.LittleEndian.Uint32(b[14:]) != 3 {
		t.Fatalf("success=%x", b)
	}
}

func TestCurrentDisjointMultiSelectCapture(t *testing.T) {
	captured := []byte{0, 255, 255, 61, 1, 0, 0, 2, 10, 0, 11, 0, 0, 0, 0, 0}
	r, e := DecodeDisjointRequest(captured)
	if e != nil || len(r.SourceSlots) != 2 || r.SourceSlots[0] != 10 || r.SourceSlots[1] != 11 {
		t.Fatalf("request=%+v err=%v", r, e)
	}
	b := DisjointSuccess(r, 121, 3037, 6)
	if len(b) != 20 || b[1] != 2 || binary.LittleEndian.Uint16(b[2:]) != 10 || binary.LittleEndian.Uint16(b[4:]) != 11 || b[9] != 1 {
		t.Fatalf("multi success=%x", b)
	}
}

func TestDisjointCNRealBatch(t *testing.T) {
	raw, err := hex.DecodeString("00ffff99ebf505171d001a001e001f0020001b001c0021000f001000110012001300140017001800190009000a000b000c000d000e0000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	req, err := DecodeDisjointRequest(raw)
	want := []uint16{29, 26, 30, 31, 32, 27, 28, 33, 15, 16, 17, 18, 19, 20, 23, 24, 25, 9, 10, 11, 12, 13, 14}
	if err != nil || req.ToolSpace != 0 || req.ToolSlot != 0xffff || req.Context != 100002713 || !slices.Equal(req.SourceSlots, want) {
		t.Fatal(req, err)
	}
	for _, index := range []int{0, 7, 8, 10, 63} {
		bad := bytes.Clone(raw)
		bad[index] = map[int]byte{0: 3, 7: 0, 8: 8, 10: 29, 63: 1}[index]
		if _, err := DecodeDisjointRequest(bad); err == nil {
			t.Fatalf("invalid request accepted at %d", index)
		}
	}
	rows := []characters.DisjointResult{
		{Item: characters.Item{Slot: 122, Template: 3037, Quantity: 55598}, Count: 75},
		{Item: characters.Item{Slot: 127, Template: 3037, Quantity: 17}, Count: 17},
	}
	b := DisjointSuccessCN(req, rows, 0x12345678)
	if len(b) != 96 || b[0] != 1 || b[1] != 23 || !bytes.Equal(b[2:48], raw[8:54]) {
		t.Fatalf("wrong source list %x", b)
	}
	// 23 source slots + two deltas puts the reserved tail across a
	// block boundary. Padding without the reserved bytes is too short.
	suffix, err := hex.DecodeString("000000027a00dd0b00004b0000007f00dd0b00001100000078563412")
	if err != nil || !bytes.Equal(b[48:76], suffix) || !bytes.Equal(b[76:], make([]byte, 20)) {
		t.Fatalf("wrong result %x", b)
	}
}

func TestDisjointCNCountsAndError(t *testing.T) {
	req := DisjointRequest{ToolSlot: 65535, SourceSlots: []uint16{9}}
	b := DisjointSuccessCN(req, nil, 42)
	if len(b) != 32 || !bytes.Equal(b[:12], []byte{1, 1, 9, 0, 0, 0, 0, 0, 42, 0, 0, 0}) {
		t.Fatalf("journal only %x", b)
	}
	if DisjointSuccessCN(DisjointRequest{}, nil, 0) != nil || DisjointSuccessCN(req, make([]characters.DisjointResult, 256), 0) != nil || DisjointSuccessCN(DisjointRequest{SourceSlots: make([]uint16, 256)}, nil, 0) != nil {
		t.Fatal("count truncated")
	}
	for _, code := range []byte{4, 19} {
		want := make([]byte, 16)
		want[1] = code
		if got := DisjointFailureCN(code); !bytes.Equal(got, want) {
			t.Fatalf("failure %x", got)
		}
	}
}
