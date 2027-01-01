package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestOathClaim567NativeWire(t *testing.T) {
	for _, v := range []struct {
		code uint16
		p    []byte
		want uint32
	}{{2405, []byte{0, 0, 0, 0, 2, 0, 0, 0}, 2}, {2416, []byte{0, 40, 0, 0, 0}, 40}} {
		got, e := DecodeOathClaim567(v.code, v.p)
		if e != nil || got != v.want {
			t.Fatal(got, e)
		}
	}
	if _, e := DecodeOathClaim567(2405, []byte{1, 0, 0, 0, 2}); e == nil {
		t.Fatal("unverified acquisition selector")
	}
	if !bytes.Equal(OathHistoryBody567(nil), make([]byte, 8)) {
		t.Fatal("empty capture changed")
	}
	rows := []characters.OathHistory567{{Name: []byte("Demo"), Item: 100610079, CreatedAt: 1798712000}, {Name: []byte("Bob"), Item: 100610043, CreatedAt: 1798713000}}
	p := OathHistoryBody567(rows)
	if binary.LittleEndian.Uint32(p) != 2 {
		t.Fatal(p)
	}
	off := 4
	for _, r := range rows {
		n := int(binary.LittleEndian.Uint32(p[off:]))
		off += 4
		if !bytes.Equal(p[off:off+n], r.Name) {
			t.Fatal("name length shifted")
		}
		off += n
		if binary.LittleEndian.Uint32(p[off:]) != r.Item || binary.LittleEndian.Uint32(p[off+4:]) != r.CreatedAt {
			t.Fatal("native history row")
		}
		off += 8
	}
	if off != len(p) {
		t.Fatal("trailing non-native word")
	}
}
