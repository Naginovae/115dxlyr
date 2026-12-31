package gamewire

import (
	"bytes"
	"testing"
)

func TestLatencyEcho567(t *testing.T) {
	for _, tick := range [][]byte{
		{0x0d, 0x8e, 0xa5, 0x4d}, // observed on the 56.7.15 character list
		{0x1e, 0xb5, 0xa5, 0x4d},
		{0xff, 0xff, 0xff, 0xff},
		{0, 0, 0, 0},
	} {
		p := make([]byte, 8)
		copy(p[1:], tick)
		want := append([]byte{1}, tick...)
		got, ok := LatencyEchoCN56(p)
		if !ok || !bytes.Equal(got, want) || p[0] != 0 {
			t.Fatalf("tick %x reply %x ok=%v", tick, got, ok)
		}
		p[1]++
		if !bytes.Equal(got, want) {
			t.Fatal("reply aliases the receive buffer")
		}
	}
	for _, p := range [][]byte{nil, make([]byte, 5), make([]byte, 7), make([]byte, 9),
		{0, 1, 2, 3, 4, 1, 0, 0}, {0, 1, 2, 3, 4, 0, 1, 0}, {0, 1, 2, 3, 4, 0, 0, 1}} {
		if b, ok := LatencyEchoCN56(p); ok || b != nil {
			t.Fatalf("unexpected reply to %x", p)
		}
	}
}

func TestLatencyEcho565(t *testing.T) {
	request := []byte{0x40, 0xdc, 0x51, 0x54, 0x43, 0, 0, 0}
	reply, ok := LatencyEchoCN56(request)
	if !ok || !bytes.Equal(reply, []byte{1, 0xdc, 0x51, 0x54, 0x43}) || request[0] != 0x40 {
		t.Fatalf("legacy probe response %x, request %x", reply, request)
	}
}
