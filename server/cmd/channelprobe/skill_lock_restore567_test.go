package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestSkillLocks567CharacterSettingsReselect(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "skill-locks.sqlite")
	db, err := characters.Open(path)
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(err)
	defer func() { db.Close() }()
	a, err := db.Create(ctx, "LockA", 0, make([]byte, 12))
	check(err)
	b, err := db.Create(ctx, "LockB", 0, make([]byte, 12))
	check(err)
	// Previous Go lock-table data and live character options coexist.
	_, err = db.SaveHotkeysCN(ctx, a.ID, 0, 19, map[uint16][]byte{0: {21, 0}, 1: {27, 0}, 64: {5, 1}})
	check(err)
	_, err = db.SaveHotkeysCN(ctx, b.ID, 0, 19, map[uint16][]byte{0: {9, 0}})
	check(err)
	_, err = db.SaveHotkeysCN(ctx, a.ID, 0, 20, map[uint16][]byte{0: {31, 0}})
	check(err)
	_, err = db.SaveHotkeysCN(ctx, a.ID, 1, 3, map[uint16][]byte{4: {57, 0}})
	check(err)
	check(db.ReplaceSkillCommands(ctx, a.ID, map[uint16][]byte{21: {8}}))
	check(db.SaveCharacterSettingsCN(ctx, a.ID, 5, map[uint16]uint16{171: 1}))
	save := func(role int64, raw string) {
		t.Helper()
		body, e := hex.DecodeString(raw)
		check(e)
		group, rows, e := gamewire.ParseCharacterSettingsCN(body)
		check(e)
		check(db.SaveCharacterSettingsCN(ctx, role, group, rows))
		reply, e := gamewire.CharacterSettingsAckCN(body)
		check(e)
		if len(reply) != 0 {
			t.Fatal("character lock save must not use keyboard acknowledgement")
		}
	}
	// Stage62 actual requests 474/476/490 and 603: full changed positions
	// for increasingly long lists, plus exact single-slot update.
	save(a.ID, "01001300010000000000620000000000")
	save(a.ID, "0100130002000000000062000100eb00")
	save(a.ID, "010013000b0000000000090001001f000200410003004400040048000500490006006100070062000800eb000900ec000a00020100000000")
	// Actual unlock form previously captured in the existing lock test:
	// explicit 0xffff is a present terminator, never missing data.
	save(a.ID, "01001400010000000000ffff00000000")
	restore := func(id int64) []byte {
		t.Helper()
		groups, e := db.CharacterSettingsCN(ctx, id)
		check(e)
		body, e := gamewire.CharacterSettingsSnapshotCN(groups)
		check(e)
		frames := 0
		check(restoreHotkeysForVersionCN(ctx, db, id, func(kind byte, op uint16, p []byte) error {
			if kind != 0 || op != 2822 || p[2] == 19 || p[2] == 20 {
				t.Fatalf("duplicate lock restore %d/%d %x", kind, op, p[:6])
			}
			frames++
			return nil
		}, true))
		if frames != 6 {
			t.Fatalf("keyboard/chat scope changed: %d", frames)
		}
		return body
	}
	slot := func(body []byte, group byte, key int, value uint16, presence byte) {
		t.Helper()
		pos := 557
		if group == 20 {
			pos = 945
		}
		if body[pos] != group || body[pos+1] != 1 || binary.LittleEndian.Uint16(body[pos+4+key*2:]) != value || body[pos+4+256+key] != presence {
			t.Fatalf("group %d key %d not restored with value %d presence %d", group, key, value, presence)
		}
	}
	for _, restart := range []bool{false, true} {
		if restart {
			check(db.Close())
			db, err = characters.Open(path)
			check(err)
		}
		// Different role has its own prior lock, not A's saved values.
		other := restore(b.ID)
		slot(other, 19, 0, 9, 1)
		slot(other, 19, 1, 65535, 0)
		slot(other, 20, 0, 65535, 0)
		body := restore(a.ID)
		for i, id := range []uint16{9, 31, 65, 68, 72, 73, 97, 98, 235, 236, 258} {
			slot(body, 19, i, id, 1)
		}
		slot(body, 19, 64, 261, 1)
		slot(body, 20, 0, 65535, 1)
		keys, e := db.LoadHotkeysCN(ctx, a.ID, 3)
		check(e)
		cmds, e := db.SkillCommands(ctx, a.ID)
		check(e)
		g, e := db.CharacterSettingsCN(ctx, a.ID)
		check(e)
		if !bytes.Equal(keys.Account[4], []byte{57, 0}) || !bytes.Equal(cmds[21], []byte{8}) || g[5][171] != 1 {
			t.Fatal("lock altered guide, keyboard or command")
		}
	}
	// New unlock after relog must remain explicit and override old value.
	save(a.ID, "01001300010000000000ffff00000000")
	slot(restore(a.ID), 19, 0, 65535, 1)
	slot(restore(b.ID), 19, 0, 9, 1)
}
