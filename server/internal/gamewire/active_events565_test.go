package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCalendarEvents565DetailedAndPlain(t *testing.T) {
	detail := CalendarEntry565{Title: "活动", Window: "abc", Category: 3, Start: 1, End: 258}
	body, err := CalendarEvents565([]uint16{801, 313}, map[uint16]CalendarEntry565{313: detail})
	if err != nil {
		t.Fatal(err)
	}
	// GBK title length is four bytes. The plain switch must immediately follow
	// the detail's final calendar byte, with alignment applied only at the end.
	want := []byte{
		2, 0, 0x39, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 3,
		4, 0, 0, 0, 0xbb, 0xee, 0xb6, 0xaf, 0, 0, 0, 0, 0, 0, 0, 0,
		1, 0, 0, 0, 2, 1, 0, 0, 3, 0, 0, 0, 'a', 'b', 'c', 0, 0, 0, 0, 1,
		0x21, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	if !bytes.Equal(body, want) {
		t.Fatalf("got %x want %x", body, want)
	}
	if _, err := CalendarEvents565(nil, map[uint16]CalendarEntry565{313: detail}); err == nil {
		t.Fatal("orphan calendar entry")
	}
	for _, change := range []func(*CalendarEntry565){
		func(d *CalendarEntry565) { d.Start = d.End },
		func(d *CalendarEntry565) { d.Category = 5 },
		func(d *CalendarEntry565) { d.Title = "" },
		func(d *CalendarEntry565) { d.Window = "a\x00b" },
	} {
		bad := detail
		change(&bad)
		if _, err := CalendarEvents565([]uint16{313}, map[uint16]CalendarEntry565{313: bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestActiveEvents565PlainLayout(t *testing.T) {
	body, err := ActiveEvents565([]uint16{812, 627, 1007})
	if err != nil {
		t.Fatal(err)
	}
	if len(body)%4 != 0 {
		t.Fatalf("length %d not 4-byte aligned", len(body))
	}
	if got := binary.LittleEndian.Uint16(body[0:]); got != 3 {
		t.Fatalf("count=%d want 3", got)
	}
	// first entry: u16 id, u32 color, u32 start len, u32 end len, u8 hasDetails; 15 bytes each
	want := []uint16{627, 812, 1007}
	off := 2
	for i, id := range want {
		if got := binary.LittleEndian.Uint16(body[off:]); got != id {
			t.Fatalf("entry[%d] id=%d want %d", i, got, id)
		}
		if got := binary.LittleEndian.Uint32(body[off+2:]); got != 0 {
			t.Fatalf("entry[%d] color=%d want 0", i, got)
		}
		if got := binary.LittleEndian.Uint32(body[off+6:]); got != 0 {
			t.Fatalf("entry[%d] start len=%d want 0", i, got)
		}
		if got := binary.LittleEndian.Uint32(body[off+10:]); got != 0 {
			t.Fatalf("entry[%d] end len=%d want 0", i, got)
		}
		if body[off+14] != 0 {
			t.Fatalf("entry[%d] hasDetails=%d want 0", i, body[off+14])
		}
		off += 15
	}
	// terminator plus zero padding
	for i := off; i < len(body); i++ {
		if body[i] != 0 {
			t.Fatalf("byte %d after entries = %d want 0", i, body[i])
		}
	}
	if got, wantLen := len(body), 2+3*15+1; (got+3)/4*4 != got || got < wantLen || got-wantLen > 3 {
		t.Fatalf("length=%d want %d padded to 4 (got len %d)", got, wantLen, got)
	}
}

func TestActiveEvents565RejectsInvalid(t *testing.T) {
	if _, err := ActiveEvents565([]uint16{0}); err == nil {
		t.Fatal("id 0 accepted")
	}
	if _, err := ActiveEvents565([]uint16{11000}); err == nil {
		t.Fatal("id 11000 accepted")
	}
	if _, err := ActiveEvents565([]uint16{627, 627}); err == nil {
		t.Fatal("duplicate accepted")
	}
	if body, err := ActiveEvents565(nil); err != nil || len(body) != 4 || !(body[0] == 0 && body[1] == 0) {
		t.Fatalf("empty list: body=%x err=%v", body, err)
	}
}
