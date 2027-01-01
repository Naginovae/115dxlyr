package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestGuildGuardianHUD567NativeRefresh(t *testing.T) {
	var s guildGuardianHUD567
	var ids []uint16
	var rows [][]byte
	send := func(k byte, id uint16, b []byte) error {
		if k != 0 {
			t.Fatal(k)
		}
		ids = append(ids, id)
		rows = append(rows, bytes.Clone(b))
		return nil
	}
	sync := func(role int64, buff uint32, force bool) {
		t.Helper()
		if e := s.sync(role, buff, force, send); e != nil {
			t.Fatal(e)
		}
	}
	sync(1, 1280, false)
	if len(ids) != 1 || ids[0] != 473 || len(rows[0]) != 17 || rows[0][0] != 1 || binary.LittleEndian.Uint32(rows[0][1:]) != 1280 || !bytes.Equal(rows[0][5:], make([]byte, 12)) {
		t.Fatal(ids, rows)
	}
	sync(1, 1280, false)
	if len(ids) != 1 {
		t.Fatal("unnecessary repeated icon")
	}
	sync(1, 1280, true)
	if len(ids) != 2 || ids[1] != 473 {
		t.Fatal(ids)
	}
	sync(1, 1279, false)
	if len(ids) != 4 || ids[2] != 474 || len(rows[2]) != 5 || binary.LittleEndian.Uint32(rows[2][1:]) != 1280 || ids[3] != 473 {
		t.Fatal(ids, rows)
	}
	sync(1, 0, false)
	if len(ids) != 5 || ids[4] != 474 {
		t.Fatal(ids)
	}
	sync(2, 0, false)
	if len(ids) != 5 {
		t.Fatal("other role leaked")
	}
}
