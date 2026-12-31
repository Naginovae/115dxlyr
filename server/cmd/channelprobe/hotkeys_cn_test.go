package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestKeyboardCNReselectAndRelog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "save.sqlite")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := characters.Open(path)
	check(err)
	defer func() { db.Close() }()
	role, err := db.Create(t.Context(), "KeyTest", 0, make([]byte, 12))
	check(err)
	var replies, frames [][]byte
	send := func(kind byte, id uint16, p []byte) error {
		switch {
		case kind == 1 && id == 2377:
			replies = append(replies, bytes.Clone(p))
		case kind == 0 && id == 2822:
			packed, ok, err := gamewire.PackNotificationCN(kind, id, p)
			check(err)
			if !ok || len(p) != 5122 {
				t.Fatal("missing keyboard compression")
			}
			z, err := zlib.NewReader(bytes.NewReader(packed))
			check(err)
			got, err := io.ReadAll(z)
			check(err)
			check(z.Close())
			if !bytes.Equal(got, p) {
				t.Fatal("incorrect compressed keyboard")
			}
			frames = append(frames, got)
		default:
			t.Fatalf("unexpected keyboard response %d/%d", kind, id)
		}
		return nil
	}
	// Exact C2377 keyboard + empty chat delta from the same Apply click.
	req := []byte{6, 1, 3, 0, 2, 0, 0, 0, 4, 0, 0x39, 0, 5, 0, 0x4e, 0}
	check(saveHotkeysCN(t.Context(), db, role.ID, req, send))
	if len(replies) != 1 || len(replies[0]) != 40 || !bytes.Equal(replies[0][17:29], []byte{4, 0, 57, 0, 0, 3, 5, 0, 78, 0, 0, 3}) || len(frames) != 2 {
		t.Fatal("missing keyboard ACK or snapshot pair")
	}
	check(saveHotkeysCN(t.Context(), db, role.ID, []byte{0xc0, 1, 7, 4, 0, 0, 0, 0}, send))
	if len(replies) != 1 || len(frames) != 4 {
		t.Fatal("incorrect chat save reply")
	}
	for _, restart := range []bool{false, true} {
		if restart {
			check(db.Close())
			db, err = characters.Open(path)
			check(err)
		}
		frames = nil
		check(restoreHotkeysCN(t.Context(), db, role.ID, send))
		if len(frames) != 6 {
			t.Fatal(len(frames))
		}
		for i, group := range []byte{3, 3, 4, 4, 7, 7} {
			if frames[i][1] != byte(1-i%2) || frames[i][2] != group || frames[i][3] != 3 {
				t.Fatal("scope or group order")
			}
		}
		b := frames[0]
		if b[4] != 1 || !bytes.Equal(b[14:18], []byte{57, 0, 78, 0}) || b[326] != 1 || b[327] != 1 || frames[1][4] != 0 || frames[2][4] != 0 {
			t.Fatal("keyboard lost or wrong offsets")
		}
	}
	chat := make([]byte, 72)
	chat[1], chat[2], chat[4], chat[8] = 1, 7, 1, 9
	copy(chat[10:], []byte("//town"))
	frames = nil
	check(saveHotkeysCN(t.Context(), db, role.ID, chat, send))
	if !bytes.Equal(frames[0][546:606], chat[10:70]) || frames[0][615] != 1 {
		t.Fatal("chat row lost")
	}
	for _, bad := range [][]byte{nil, req[:8], append(bytes.Clone(req[:12]), req[8:12]...), {0, 1, 4, 0, 1, 0, 0, 0, 158, 0, 0, 0, 0, 0, 0, 0}, {0, 2, 3, 0, 0, 0, 0, 0}} {
		if err := saveHotkeysCN(t.Context(), db, role.ID, bad, send); err == nil {
			t.Fatal("accepted invalid change")
		}
	}
	if len(replies) != 1 || len(frames) != 2 {
		t.Fatal("acknowledged invalid request")
	}
	unset := []byte{0, 0, 4, 0, 1, 0, 0, 0, 157, 0, 255, 255, 0, 0, 0, 0}
	check(saveHotkeysCN(t.Context(), db, role.ID, unset, send))
	if binary.LittleEndian.Uint16(frames[3][320:]) != 65535 || frames[3][479] != 1 || replies[1][9] != 0 || replies[1][10] != 1 {
		t.Fatal("explicit unbind lost")
	}
}
