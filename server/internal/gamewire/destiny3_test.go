package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestDestiny3Entry(t *testing.T) {
	if err := DecodeDestiny3Entry(nil); err != nil {
		t.Fatal(err)
	}
	for _, body := range [][]byte{{0}, make([]byte, 16)} {
		if DecodeDestiny3Entry(body) == nil {
			t.Fatalf("accepted entry fields %x", body)
		}
	}
}

func TestDestiny3EndlessFrames(t *testing.T) {
	for _, size := range []int{8, 16} {
		for _, tc := range []struct {
			op         uint16
			a, b, want byte
		}{{2501, 0, 0, 0}, {2501, 1, 0, 1}, {2502, 0x40, 8, 8}, {2503, 0, 0, 0}} {
			body := make([]byte, size)
			body[0], body[1] = tc.a, tc.b
			if got, err := DecodeDestiny3Endless(tc.op, body); err != nil || got != tc.want {
				t.Fatal(tc, got, err)
			}
			body[size-1] = 1
			if _, err := DecodeDestiny3Endless(tc.op, body); err == nil {
				t.Fatal("nonzero tail", tc)
			}
		}
	}
	for _, tc := range []struct {
		op   uint16
		body []byte
	}{
		{2501, nil}, {2501, make([]byte, 17)}, {2501, []byte{2, 0, 0, 0, 0, 0, 0, 0}},
		{2502, make([]byte, 8)}, {2503, []byte{1, 0, 0, 0, 0, 0, 0, 0}}, {2504, make([]byte, 8)},
	} {
		if _, err := DecodeDestiny3Endless(tc.op, tc.body); err == nil {
			t.Fatal("invalid command", tc)
		}
	}
}

func TestDestiny3EntryReply(t *testing.T) {
	boards := [5][2]byte{{1, 0}, {2, 1}, {8, 2}, {7, 3}, {9, 4}}
	want := []byte{1, 0, 0, 0, 0, 1, 0, 2, 1, 8, 2, 7, 3, 9, 4}
	if got := Destiny3EntryReply(boards); !bytes.Equal(got, want) {
		t.Fatalf("S1944 = %x, want %x", got, want)
	}
}

func TestDestiny3Node(t *testing.T) {
	// First observed node, after selecting a card in 400002337.
	start := make([]byte, 16)
	start[0] = 0x78
	if p, n, marked, err := DecodeDestiny3Node(start); err != nil || p != 0 || n != 0 || marked {
		t.Fatalf("start node = %d/%d, marked=%v, err=%v", p, n, marked, err)
	}
	b := []byte{0xff, 4, 15, 8, 7, 6, 5, 1, 4, 3, 2, 1, 0, 0, 0, 0}
	if p, n, marked, err := DecodeDestiny3Node(b); err != nil || p != 4 || n != 15 || !marked {
		t.Fatalf("last node = %d/%d, marked=%v, err=%v", p, n, marked, err)
	}
	for _, size := range []int{0, 8, 12, 15, 17, 32} {
		if _, _, _, err := DecodeDestiny3Node(make([]byte, size)); err == nil {
			t.Fatalf("accepted %d-byte C1945", size)
		}
	}
	for _, i := range []int{1, 2, 7, 12, 13, 14, 15} {
		bad := bytes.Clone(b)
		bad[i]++
		if _, _, _, err := DecodeDestiny3Node(bad); err == nil {
			t.Fatalf("accepted invalid C1945 byte %d", i)
		}
	}
}

func TestDestiny3Result(t *testing.T) {
	for _, size := range []int{8, 16} {
		b := make([]byte, size)
		for p := 0; p < 5; p++ {
			binary.LittleEndian.PutUint32(b, uint32(p))
			if got, err := DecodeDestiny3Result(b); err != nil || got != p {
				t.Fatalf("C1895 %x = %d, %v", b, got, err)
			}
		}
		for i := range b {
			bad := bytes.Clone(b)
			bad[i]++
			if _, err := DecodeDestiny3Result(bad); err == nil {
				t.Fatalf("accepted invalid C1895 %x", bad)
			}
		}
	}
	for _, size := range []int{0, 4, 7, 9, 12, 15, 17, 24} {
		if _, err := DecodeDestiny3Result(make([]byte, size)); err == nil {
			t.Fatalf("accepted %d-byte C1895", size)
		}
	}
}

func TestDestiny3ResultReply(t *testing.T) {
	rewards := [5][2]uint32{{0x11223344, 2}, {}, {0x12345678, 0}, {0xffffffff, 1}, {9, 0x102}}
	want := []byte{
		1, 5, 0, 0, 0, 0x78, 0x56, 0x34, 0x12,
		0x44, 0x33, 0x22, 0x11, 2, 0, 0, 0,
		0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0,
		0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0,
		0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0,
		9, 0, 0, 0, 2, 1, 0, 0,
		0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0,
		0,
	}
	if got := Destiny3ResultReply(5, 0x12345678, rewards); !bytes.Equal(got, want) {
		t.Fatalf("S1895 = %x, want %x", got, want)
	}
}

func TestDestiny3Choice(t *testing.T) {
	// CN 56.5.15, 2026-12-30, first C1897 before the starting node.
	body := []byte{0, 0, 0, 0, 3, 0, 0, 0, 246, 0, 0, 0, 0, 0, 0, 0}
	if got, err := DecodeDestiny3Choice(body); err != nil || got != [4]uint32{0, 3, 246, 0} {
		t.Fatalf("choice %v: %v", got, err)
	}
	for _, size := range []int{0, 8, 12, 15, 17, 32} {
		if _, err := DecodeDestiny3Choice(make([]byte, size)); err == nil {
			t.Fatalf("accepted %d-byte C1897", size)
		}
	}
}
