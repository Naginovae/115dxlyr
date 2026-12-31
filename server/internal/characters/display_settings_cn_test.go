package characters

import (
	"maps"
	"path/filepath"
	"sync"
	"testing"
)

func TestDisplaySettingsCNSparseRestore(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "display.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	empty, err := s.DisplaySettingsCN(ctx)
	if err != nil || len(empty) != 0 {
		t.Fatalf("new account has settings: %v %v", empty, err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO account_display_settings_cn VALUES('another',0,1),('another',80,8)"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDisplaySettingsCN(ctx, map[uint16]uint16{0: 65535, 54: 1, 297: 65535}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDisplaySettingsCN(ctx, map[uint16]uint16{54: 0, 100: 90}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDisplaySettingsCN(ctx, nil); err != nil {
		t.Fatal(err)
	}
	s.Close()
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s = reopened
	want := map[uint16]uint16{0: 65535, 54: 0, 100: 90, 297: 65535}
	got, err := s.DisplaySettingsCN(ctx)
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("reopened settings: %v %v", got, err)
	}
	delete(got, 0)
	if got, err = s.DisplaySettingsCN(ctx); err != nil || !maps.Equal(got, want) {
		t.Fatal("returned mutable account state", got, err)
	}
}

func TestDisplaySettingsCNRollback(t *testing.T) {
	ctx := t.Context()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := map[uint16]uint16{0: 1, 297: 3}
	if err = s.SaveDisplaySettingsCN(ctx, want); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []uint16{298, 65535} {
		if err := s.SaveDisplaySettingsCN(ctx, map[uint16]uint16{0: 100, invalid: 0}); err == nil {
			t.Fatalf("accepted key %d", invalid)
		}
	}
	// Whichever setting runs first succeeds, the second fails inside
	// the transaction. Neither may survive the rollback.
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER reject_second BEFORE UPDATE ON account_display_settings_cn
		WHEN EXISTS(SELECT 1 FROM account_display_settings_cn WHERE setting_value=90)
		BEGIN SELECT RAISE(ABORT,'forced write failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDisplaySettingsCN(ctx, map[uint16]uint16{0: 90, 297: 90}); err == nil {
		t.Fatal("failed transaction committed")
	}
	if got, err := s.DisplaySettingsCN(ctx); err != nil || !maps.Equal(got, want) {
		t.Fatal("failed patch changed settings", got, err)
	}
}

func TestDisplaySettingsCNConcurrentMerge(t *testing.T) {
	ctx := t.Context()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	for i := uint16(0); i < 32; i++ {
		wg.Go(func() {
			if err := s.SaveDisplaySettingsCN(ctx, map[uint16]uint16{i: i + 1, 296: i, 297: i}); err != nil {
				t.Error(err)
				return
			}
			opts, err := s.DisplaySettingsCN(ctx)
			if err != nil || opts[296] != opts[297] {
				t.Error("partially committed update", opts, err)
			}
		})
	}
	wg.Wait()
	got, err := s.DisplaySettingsCN(ctx)
	if err != nil || len(got) != 34 {
		t.Fatal(got, err)
	}
	for i := uint16(0); i < 32; i++ {
		if got[i] != i+1 {
			t.Fatalf("lost change to key %d", i)
		}
	}
}
