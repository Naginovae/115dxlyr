package main

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestGuildTrainerMatch567NativeOneRun(t *testing.T) {
	var s guildTrainerDungeon567
	var ids []uint16
	var rows [][]byte
	send := func(kind byte, id uint16, b []byte) error {
		if kind != 0 {
			t.Fatal(kind)
		}
		ids = append(ids, id)
		rows = append(rows, bytes.Clone(b))
		return nil
	}
	active := characters.GuildTrainerMatch567{Buff: 1281, Attack: 50, Speed: 4}
	active.States[3] = 3
	active.States[11] = 3
	enter := func(role int64, run string, state characters.GuildTrainerMatch567, want bool) {
		t.Helper()
		v, e := s.enter(role, run, state, send)
		if e != nil || v != want {
			t.Fatal(v, e)
		}
	}
	enter(1, "unlock-only", characters.GuildTrainerMatch567{}, false)
	if len(ids) != 0 {
		t.Fatal(ids)
	}
	enter(1, "unlock-only", active, false)
	if len(ids) != 0 {
		t.Fatal("late same run activation")
	}
	enter(1, "selected-new", active, true)
	if len(ids) != 2 || ids[0] != 1814 || ids[1] != 473 || len(rows[0]) != 16 || rows[0][3] != 3 || rows[0][11] != 3 || len(rows[1]) != 17 || rows[1][0] != 1 || binary.LittleEndian.Uint32(rows[1][1:]) != 1281 || !bytes.Equal(rows[1][5:], make([]byte, 12)) {
		t.Fatal(ids, rows)
	}
	enter(1, "selected-new", active, false)
	if len(ids) != 2 {
		t.Fatal("new room repeated grant")
	}
	enter(1, "rechallenge", active, true)
	if len(ids) != 5 || ids[2] != 474 || ids[3] != 1814 || ids[4] != 473 {
		t.Fatal(ids)
	}
	if e := s.leave(1, send); e != nil {
		t.Fatal(e)
	}
	if len(ids) != 6 || ids[5] != 474 || len(rows[5]) != 5 || binary.LittleEndian.Uint32(rows[5][1:]) != 1281 {
		t.Fatal(ids, rows)
	}
	if e := s.leave(1, send); e != nil || len(ids) != 6 {
		t.Fatal("repeated removal", e)
	}
	enter(2, "other-role", characters.GuildTrainerMatch567{}, false)
	if len(ids) != 6 {
		t.Fatal("other role leaked")
	}
}
