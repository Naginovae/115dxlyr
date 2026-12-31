package pvf

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestInspectionCacheRaw(t *testing.T) {
	filename := makeScriptCache(t, strings.Repeat("a", 64), map[string][]byte{"a": {0, 0, 0, 0}})
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TABLE meta; CREATE TABLE artifacts(name TEXT PRIMARY KEY,payload BLOB,sha256 BLOB)"); err != nil {
		t.Fatal(err)
	}
	raw := sampleCompiledTable()
	hash := sha256.Sum256(raw)
	for _, name := range []string{compiledPrefix + "raid.ctp", "other:raid.ctp"} {
		if _, err := db.Exec("INSERT INTO artifacts VALUES(?,?,?)", name, raw, hash[:]); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if a, err := OpenScriptCache(filename); !errors.Is(err, ErrInvalidArchive) {
		a.Close()
		t.Fatal("server accepted unmerged export", err)
	}
	a, err := OpenInspectionCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.Snapshot().Checksum != "" {
		t.Fatal("raw cache reported a merge fingerprint")
	}
	if _, err := a.scripts.db.Exec("DELETE FROM scripts"); err == nil {
		t.Fatal("inspection cache writable")
	}
	if names, err := a.CachedCompiledPaths(); err != nil || !slices.Equal(names, []string{"raid.ctp"}) {
		t.Fatal(names, err)
	}
	stop := errors.New("stop")
	if err := a.VisitCacheEntries(func(_, _ string, _ []byte) error { return stop }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	var visited []string
	err = a.VisitCacheEntries(func(table, name string, payload []byte) error {
		visited = append(visited, table)
		if table == "artifacts" && !slices.Equal(payload, raw) {
			t.Fatalf("changed artifact %s", name)
		}
		return nil
	})
	if err != nil || !slices.Equal(visited, []string{"artifacts", "artifacts", "scripts"}) {
		t.Fatal(visited, err)
	}
}

func TestInspectionCacheValidation(t *testing.T) {
	filename := makeScriptCache(t, "invalid", map[string][]byte{"a": {0, 0, 0, 0}})
	if a, err := OpenInspectionCache(filename); !errors.Is(err, ErrInvalidArchive) {
		a.Close()
		t.Fatal("malformed source accepted", err)
	}
	filename = makeScriptCache(t, strings.Repeat("1", 64), map[string][]byte{"a": {0, 0, 0, 0}})
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE scripts SET payload=X'00'"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := OpenInspectionCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if names, err := a.CachedCompiledPaths(); err != nil || len(names) != 0 {
		t.Fatal(names, err)
	}
	if err := a.VisitCacheEntries(func(_, _ string, _ []byte) error {
		t.Fatal("corrupt payload reached visitor")
		return nil
	}); !errors.Is(err, ErrInvalidArchive) {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename+"-wal", []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	if a, err := OpenInspectionCache(filename); !errors.Is(err, ErrInvalidArchive) {
		a.Close()
		t.Fatal("ignored pending WAL", err)
	}
}
