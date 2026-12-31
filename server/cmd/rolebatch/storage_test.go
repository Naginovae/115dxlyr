package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
)

// Simulate closing the console before the server's final WAL checkpoint.
// Files copied here are disposable test databases with no concurrent writer.
func TestPendingWALAndPublishConflict(t *testing.T) {
	ctx := context.Background()
	a := testApp(t)
	if err := os.MkdirAll(filepath.Dir(a.path), 0700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "source.sqlite")
	s, err := characters.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Create(ctx, "写在日志", 0, make([]byte, 12)); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal"} {
		b, e := os.ReadFile(src + suffix)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(a.path+suffix, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	view, stamp, err := a.inspect(ctx)
	if err != nil || len(view.Roles) != 1 || view.Roles[0].Name != "写在日志" {
		t.Fatal(view.Roles, err)
	}
	stage := filepath.Join(t.TempDir(), "stage.sqlite")
	if actual, err := a.snapshot(ctx, stage); err != nil || actual != stamp {
		t.Fatal(actual, stamp, err)
	}
	st, err := characters.Open(stage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.Create(ctx, "测试提交", 1, make([]byte, 12)); err != nil {
		t.Fatal(err)
	}
	if err = st.Close(); err != nil {
		t.Fatal(err)
	}
	backup, err := a.publish(ctx, stage, stamp)
	if err != nil {
		t.Fatal(err)
	}
	view, _, err = a.inspect(ctx)
	if err != nil || len(view.Roles) != 2 {
		t.Fatal(view.Roles, err)
	}
	prev, _, err := (&app{path: backup}).inspect(ctx)
	if err != nil || len(prev.Roles) != 1 || prev.Roles[0].Name != "写在日志" {
		t.Fatal(prev.Roles, err)
	}
	if _, err = a.publish(ctx, stage, stamp); !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
}
