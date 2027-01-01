package characters

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyPreferencesActualMigrationCN(t *testing.T) {
	src := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if src == "" {
		t.Skip("requires migrated snapshot")
	}
	ck := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	f := filepath.Join(t.TempDir(), "settings.sqlite")
	in, e := os.Open(src)
	ck(e)
	out, e := os.Create(f)
	ck(e)
	_, e = io.Copy(out, in)
	ck(e)
	ck(out.Close())
	ck(in.Close())
	ctx := t.Context()
	s, e := Open(f)
	ck(e)
	defer s.Close()
	before, e := s.DisplaySettingsCN(ctx)
	ck(e)
	report, e := s.MigrateLegacyPreferencesCN(ctx, true)
	ck(e)
	if report.HotkeyGroups != 2 || report.DisplayKeys != 16 {
		t.Fatalf("migration %+v", report)
	}
	key, e := s.LoadHotkeysCN(ctx, 1, 3)
	ck(e)
	if len(key.Account) != 7 || !bytes.Equal(key.Account[8], []byte{0x3e, 0}) {
		t.Fatal("account keyboard data mismatch", key)
	}
	chat, e := s.LoadHotkeysCN(ctx, 1, 7)
	ck(e)
	if len(chat.Account) != 1 || len(chat.Account[0]) != 60 || !bytes.Equal(chat.Account[0][:4], []byte{0x2f, 0x2f, 0xd2, 0xc6}) {
		t.Fatal("chat shortcut data mismatch")
	}
	after, e := s.DisplaySettingsCN(ctx)
	ck(e)
	if len(after) != 41 || after[50] != 0 || after[294] != 1967 {
		t.Fatalf("display migration count/value %d %d %d", len(after), after[50], after[294])
	}
	for k, v := range before {
		if after[k] != v {
			t.Fatal("existing setting overwritten", k)
		}
	}
	// Current edit must win and second run cannot recreate any old key/group.
	_, e = s.SaveHotkeysCN(ctx, 1, 1, 3, map[uint16][]byte{8: {1, 0}})
	ck(e)
	ck(s.SaveDisplaySettingsCN(ctx, map[uint16]uint16{294: 1280}))
	ck(s.Close())
	s, e = Open(f)
	ck(e)
	defer s.Close()
	report, e = s.MigrateLegacyPreferencesCN(ctx, true)
	ck(e)
	if report.HotkeyGroups != 0 || report.DisplayKeys != 0 {
		t.Fatalf("replay %v", report)
	}
	key, e = s.LoadHotkeysCN(ctx, 1, 3)
	ck(e)
	if !bytes.Equal(key.Account[8], []byte{1, 0}) {
		t.Fatal("old hotkey returned")
	}
	after, e = s.DisplaySettingsCN(ctx)
	ck(e)
	if after[294] != 1280 {
		t.Fatal("old display returned")
	}
}
