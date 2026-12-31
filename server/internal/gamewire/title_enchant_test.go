package gamewire

import (
	"bytes"
	"testing"
)

func TestDecodeTitleEnchant(t *testing.T) {
	for _, tc := range []struct {
		body [16]byte
		want TitleEnchantRequest
	}{
		{[16]byte{0, 0x34, 0x12, 0, 0x78, 0x56}, TitleEnchantRequest{0, 0x1234, 0, 0x5678}},
		{[16]byte{0, 1, 0, 3}, TitleEnchantRequest{0, 1, 3, 0}},
		{[16]byte{0, 255, 127, 7, 255, 127}, TitleEnchantRequest{0, 32767, 7, 32767}},
	} {
		if got, err := DecodeTitleEnchant(tc.body[:]); err != nil || got != tc.want {
			t.Fatalf("C272 %x got %+v %v, want %+v", tc.body, got, err, tc.want)
		}
	}
}

func TestDecodeTitleEnchantRejectsInvalidAddressOrExtension(t *testing.T) {
	valid := [16]byte{0, 1, 0, 0, 2}
	for _, p := range [][]byte{nil, valid[:6], valid[:15], append(valid[:], 0)} {
		if _, err := DecodeTitleEnchant(p); err == nil {
			t.Fatalf("accepted C272 length %d", len(p))
		}
	}
	for _, change := range [][2]byte{{0, 3}, {1, 0}, {2, 128}, {3, 4}, {4, 1}, {5, 128}, {6, 1}, {15, 1}} {
		p := valid
		p[change[0]] = change[1]
		if _, err := DecodeTitleEnchant(p[:]); err == nil {
			t.Fatalf("accepted invalid C272 %x", p)
		}
	}
}

func TestTitleEnchantResponse(t *testing.T) {
	r := TitleEnchantRequest{SourceSlot: 11, TargetSpace: 3, TargetSlot: 0x1234}
	for _, tc := range []struct {
		pool             uint16
		index, low, high byte
	}{
		{30018, 2, 66, 117},
		{30007, 9, 55, 117},
	} {
		want := []byte{1, 3, 0x34, 0x12, 0, 0, 0, 0, 0, tc.low, tc.high, tc.index, 0, 0, 0, 0}
		if got := TitleEnchantSuccess(r, tc.pool, tc.index); !bytes.Equal(got, want) {
			t.Fatalf("C272 success %x, want %x", got, want)
		}
	}
	if got := TitleEnchantFailure(); !bytes.Equal(got, []byte{0, 7, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("C272 failure %x", got)
	}
}
