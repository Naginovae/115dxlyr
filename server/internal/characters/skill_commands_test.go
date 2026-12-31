package characters

import (
	"bytes"
	"maps"
	"path/filepath"
	"testing"
)

func skillCommandStore(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func checkSkillCommands(t *testing.T, s *Store, role int64, want map[uint16][]byte) {
	t.Helper()
	got, err := s.SkillCommands(t.Context(), role)
	if err != nil || !maps.EqualFunc(got, want, bytes.Equal) {
		t.Fatalf("skill commands %v, want %v, err %v", got, want, err)
	}
}

func TestSkillCommandsReopenReplaceAndReset(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "commands.sqlite")
	s := skillCommandStore(t, path)
	a, err := s.Create(ctx, "SwordOne", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, "SwordTwo", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	checkSkillCommands(t, s, a.ID, nil)
	first := map[uint16][]byte{21: {8}, 22: {}, 23: nil, 65535: {0, 7, 0, 255}}
	second := map[uint16][]byte{21: {2, 3, 8}}
	if err := s.ReplaceSkillCommands(ctx, a.ID, first); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceSkillCommands(ctx, b.ID, second); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = skillCommandStore(t, path)
	checkSkillCommands(t, s, a.ID, first)
	checkSkillCommands(t, s, b.ID, second)
	for _, commands := range []map[uint16][]byte{{21: {9}}, {}, first, nil} {
		if err := s.ReplaceSkillCommands(ctx, a.ID, commands); err != nil {
			t.Fatal(err)
		}
		checkSkillCommands(t, s, a.ID, commands)
		checkSkillCommands(t, s, b.ID, second)
	}
}

func TestSkillCommandsLimitsAndRollback(t *testing.T) {
	ctx := t.Context()
	s := skillCommandStore(t, filepath.Join(t.TempDir(), "commands.sqlite"))
	role, err := s.Create(ctx, "Sword", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	maximum := make(map[uint16][]byte)
	for id := uint16(1); id <= 255; id++ {
		maximum[id] = []byte{byte(id)}
	}
	maximum[1] = bytes.Repeat([]byte{7}, 255)
	if err := s.ReplaceSkillCommands(ctx, role.ID, maximum); err != nil {
		t.Fatal(err)
	}
	checkSkillCommands(t, s, role.ID, maximum)
	tooMany := maps.Clone(maximum)
	tooMany[256] = []byte{8}
	for _, bad := range []map[uint16][]byte{tooMany, {0: {1}}, {21: make([]byte, 256)}} {
		if err := s.ReplaceSkillCommands(ctx, role.ID, bad); err == nil {
			t.Fatal("invalid command list accepted")
		}
		checkSkillCommands(t, s, role.ID, maximum)
	}
	// Force a database error after the old snapshot has already been deleted.
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER reject_command BEFORE INSERT ON character_skill_commands
		BEGIN SELECT RAISE(ABORT,'test rollback'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceSkillCommands(ctx, role.ID, map[uint16][]byte{21: {8}}); err == nil {
		t.Fatal("insert failure ignored")
	}
	checkSkillCommands(t, s, role.ID, maximum)
	if err := s.Delete(ctx, role.Slot, role.Name); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{-1, 0, role.ID, role.ID + 1} {
		if _, err := s.SkillCommands(ctx, id); err == nil {
			t.Fatalf("read allowed for invalid owner %d", id)
		}
		if err := s.ReplaceSkillCommands(ctx, id, nil); err == nil {
			t.Fatalf("reset allowed for invalid owner %d", id)
		}
	}
}
