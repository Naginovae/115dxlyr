package gamewire

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"dnflocal/internal/characters"
)

func TestCNMailOpenAndClaimWire(t *testing.T) {
	for _, kind := range []byte{0, 1} {
		open := make([]byte, 16)
		open[0] = kind
		if got, err := DecodeCNMailOpen(open); err != nil || got != kind {
			t.Fatal(got, err)
		}
		want := make([]byte, 16)
		want[0], want[1] = 1, kind
		if got := CNMailOpen(kind); !bytes.Equal(got, want) {
			t.Fatalf("S96 %x", got)
		}
	}
	for _, invalid := range [][]byte{nil, make([]byte, 15), make([]byte, 17), append([]byte{2}, make([]byte, 15)...)} {
		if _, err := DecodeCNMailOpen(invalid); err == nil {
			t.Fatal("accepted invalid mailbox")
		}
	}
	input := []byte{0, 2, 0, 0, 0, 7, 0, 0, 0, 0, 0, 0, 0, 9, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	ids, err := DecodeCNMailClaim(input)
	if err != nil || !slices.Equal(ids, []uint64{7, 1<<32 + 9}) {
		t.Fatal(ids, err)
	}
	want := make([]byte, 48)
	want[0], want[2], want[14], want[34], want[38] = 1, 2, 7, 9, 1
	if got := CNMailClaim(ids); !bytes.Equal(got, want) {
		t.Fatalf("S95 %x", got)
	}
	want = make([]byte, 24)
	want[0], want[4], want[12], want[16] = 2, 7, 9, 1
	if got := CNMailRemove(ids); !bytes.Equal(got, want) {
		t.Fatalf("N98 %x", got)
	}
	for _, mutate := range []func([]byte){
		func(b []byte) { b[0] = 1 },
		func(b []byte) { b[1] = 0 },
		func(b []byte) { b[1] = 101 },
		func(b []byte) { b[1] = 1 },
		func(b []byte) { b[5] = 0 },
		func(b []byte) { b[20] = 128 },
		func(b []byte) { copy(b[13:21], b[5:13]) },
		func(b []byte) { b[21] = 1 },
	} {
		b := bytes.Clone(input)
		mutate(b)
		if _, err := DecodeCNMailClaim(b); err == nil {
			t.Fatalf("accepted malformed C95 %x", b)
		}
	}
}

func TestCNMailN97Layout(t *testing.T) {
	if b, err := CNMailList(nil); err != nil || !bytes.Equal(b, make([]byte, 8)) {
		t.Fatal(b, err)
	}
	for _, a := range []characters.MailAttachment{
		{Template: 10362429, Kind: "[material]", Count: 1500},
		{Template: 101010373, Kind: "[weapon]", Count: 1, Equipment: true, Durability: 45},
		{Template: 27001, Kind: "[weapon]", Count: 1, Equipment: true, Durability: 45, Reinforcement: 31},
		{Template: 27001, Kind: "[weapon]", Count: 1, Equipment: true, Durability: 45, AmplifyLevel: 31, AmplifyType: 1, AmplifyValue: 5},
		{Template: 100051282, Kind: "[coat]", Count: 1, Equipment: true, Durability: 45, AmplifyLevel: 13, AmplifyType: 4, AmplifyValue: 7},
		{},
	} {
		m := characters.CNMail{ID: math.MaxInt64, Sender: "系统", Gold: 777, Lifetime: 3600, Attachment: a}
		got, err := CNMailList([]characters.CNMail{m})
		if err != nil {
			t.Fatal(err)
		}
		want := make([]byte, 280)
		want[0] = 1
		binary.LittleEndian.PutUint64(want[2:], m.ID)
		want[14] = 4
		copy(want[18:], []byte{0xcf, 0xb5, 0xcd, 0xb3})
		binary.LittleEndian.PutUint32(want[22:], 777)
		binary.LittleEndian.PutUint32(want[26:], a.Template)
		binary.LittleEndian.PutUint32(want[48:], a.Template)
		if a.Equipment {
			want[46] = 9
			want[35], want[57] = 45, 45
			want[56], want[65] = max(a.Reinforcement, a.AmplifyLevel), a.AmplifyType
			binary.LittleEndian.PutUint16(want[66:], a.AmplifyValue)
		} else if a.Template != 0 {
			want[46] = 121
			binary.LittleEndian.PutUint32(want[31:], 1500)
			binary.LittleEndian.PutUint32(want[52:], 1500)
		}
		binary.LittleEndian.PutUint32(want[258:], 3600)
		if !bytes.Equal(got, want) {
			t.Fatalf("N97 template %d got %x want %x", a.Template, got, want)
		}
	}
}
