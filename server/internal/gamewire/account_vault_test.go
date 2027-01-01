package gamewire

import (
	"bytes"
	"compress/zlib"
	"dnflocal/internal/characters"
	"encoding/binary"
	"io"
	"testing"
)

func TestAccountVaultNativeBody(t *testing.T) {
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], 42)
	raw[56] = 3
	v := characters.AccountVaultState{Capacity: 8, Gold: 234, Items: []characters.Item{{Space: 12, Slot: 5, Template: 42, Quantity: 9, State: raw}}}
	b, e := AccountVaultBody(v)
	if e != nil || len(b) != 221 || !bytes.Equal(b[:9], []byte{12, 8, 0, 234, 0, 0, 0, 1, 0}) || b[9] != 5 || b[65] != 3 {
		t.Fatal(b, e)
	}
	packed, yes, e := PackNotificationCN(0, 13, b)
	if e != nil || !yes {
		t.Fatal(e)
	}
	rd, e := zlib.NewReader(bytes.NewReader(packed))
	if e != nil {
		t.Fatal(e)
	}
	defer rd.Close()
	d, e := io.ReadAll(rd)
	if e != nil || !bytes.Equal(d, b) {
		t.Fatal("compressed shared body mismatch", e)
	}
}
