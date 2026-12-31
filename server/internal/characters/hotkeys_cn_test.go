package characters

import (
	"bytes"
	"path/filepath"
	"reflect"
	"testing"
)

func openHotkeyStoreCN(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func hotkeyRoleCN(t *testing.T, s *Store, name string) int64 {
	t.Helper()
	r, err := s.Create(t.Context(), name, 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func checkHotkeysCN(t *testing.T, s *Store, role int64, group byte, want HotkeysCN) {
	t.Helper()
	got, err := s.LoadHotkeysCN(t.Context(), role, group)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("role %d group %d: got %#v want %#v, error %v", role, group, got, want, err)
	}
}

func TestHotkeysCNMergeOwnershipAndReopen(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "keys.sqlite")
	s := openHotkeyStoreCN(t, path)
	a := hotkeyRoleCN(t, s, "First")
	b := hotkeyRoleCN(t, s, "Second")
	c := hotkeyRoleCN(t, s, "Third")
	if _, err := s.db.ExecContext(ctx, "UPDATE characters SET account='other' WHERE id=?", c); err != nil {
		t.Fatal(err)
	}
	checkHotkeysCN(t, s, a, 3, HotkeysCN{})
	save := func(id int64, scope, group byte, values map[uint16][]byte) HotkeysCN {
		t.Helper()
		snapshot, err := s.SaveHotkeysCN(ctx, id, scope, group, values)
		if err != nil {
			t.Fatal(err)
		}
		checkHotkeysCN(t, s, id, group, snapshot)
		return snapshot
	}
	save(a, 1, 3, map[uint16][]byte{0: {0, 0}, 157: {3, 0}})
	personal := map[uint16][]byte{9: {44, 0}}
	save(a, 0, 3, personal)
	save(a, 0, 4, personal)
	save(b, 0, 3, personal)
	save(c, 1, 3, personal)
	shared := map[uint16][]byte{0: {0, 0}, 157: {255, 255}}
	snapshot := save(a, 1, 3, map[uint16][]byte{157: {255, 255}})
	if !reflect.DeepEqual(snapshot, HotkeysCN{Account: shared}) {
		t.Fatalf("shared switch: %#v", snapshot)
	}
	save(b, 0, 4, map[uint16][]byte{})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openHotkeyStoreCN(t, path)
	checkHotkeysCN(t, s, a, 3, HotkeysCN{Account: shared})
	checkHotkeysCN(t, s, a, 4, HotkeysCN{Character: personal})
	checkHotkeysCN(t, s, b, 3, HotkeysCN{Account: shared, Character: personal})
	checkHotkeysCN(t, s, b, 4, HotkeysCN{Character: map[uint16][]byte{}})
	checkHotkeysCN(t, s, c, 3, HotkeysCN{Account: personal})
}

func TestHotkeysCNChatScopes(t *testing.T) {
	ctx := t.Context()
	s := openHotkeyStoreCN(t, filepath.Join(t.TempDir(), "keys.sqlite"))
	id := hotkeyRoleCN(t, s, "Chat")
	if _, err := s.SaveHotkeysCN(ctx, id, 1, 7, nil); err != nil {
		t.Fatal(err)
	}
	checkHotkeysCN(t, s, id, 7, HotkeysCN{})
	own := map[uint16][]byte{9: bytes.Repeat([]byte{0x81}, 60)}
	if _, err := s.SaveHotkeysCN(ctx, id, 0, 7, own); err != nil {
		t.Fatal(err)
	}
	shared := map[uint16][]byte{0: make([]byte, 60), 9: bytes.Repeat([]byte{42}, 60)}
	for k, v := range shared {
		if _, err := s.SaveHotkeysCN(ctx, id, 1, 7, map[uint16][]byte{k: v}); err != nil {
			t.Fatal(err)
		}
	}
	checkHotkeysCN(t, s, id, 7, HotkeysCN{Account: shared, Character: own})
}

func TestHotkeysCNValidationAndRollback(t *testing.T) {
	ctx := t.Context()
	s := openHotkeyStoreCN(t, filepath.Join(t.TempDir(), "keys.sqlite"))
	role := hotkeyRoleCN(t, s, "Keys")
	change := map[uint16][]byte{7: {3, 0}}
	if _, err := s.SaveHotkeysCN(ctx, role, 0, 3, change); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct {
		id           int64
		scope, group byte
		values       map[uint16][]byte
	}{
		{role + 1, 1, 3, change}, {role, 2, 3, change}, {role, 0, 1, nil},
		{role, 1, 3, map[uint16][]byte{158: {0, 0}}}, {role, 0, 4, map[uint16][]byte{1: {3}}},
		{role, 0, 7, change}, {role, 1, 7, map[uint16][]byte{10: make([]byte, 60)}},
	} {
		if _, err := s.SaveHotkeysCN(ctx, bad.id, bad.scope, bad.group, bad.values); err == nil {
			t.Fatalf("invalid save accepted %#v", bad)
		}
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER reject_hotkey_delete BEFORE DELETE ON hotkeys_cn
		BEGIN SELECT RAISE(ABORT,'test rollback'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveHotkeysCN(ctx, role, 1, 3, change); err == nil {
		t.Fatal("missing failure on profile switch")
	}
	checkHotkeysCN(t, s, role, 3, HotkeysCN{Character: change})
	if _, err := s.db.ExecContext(ctx, "UPDATE characters SET account='deleted:test' WHERE id=?", role); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadHotkeysCN(ctx, role, 3); err == nil {
		t.Fatal("read settings for inactive role")
	}
	if _, err := s.SaveHotkeysCN(ctx, role, 0, 4, change); err == nil {
		t.Fatal("wrote settings for inactive role")
	}
}
