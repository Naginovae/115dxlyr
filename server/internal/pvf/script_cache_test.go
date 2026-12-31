package pvf

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func makeScriptCache(t *testing.T, source string, scripts map[string][]byte) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "脚本 #1.db")
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT)")
	exec("INSERT INTO meta VALUES('source',?)", source)
	exec("CREATE TABLE scripts(path TEXT PRIMARY KEY, payload BLOB, sha256 BLOB)")
	for path, payload := range scripts {
		hash := sha256.Sum256(payload)
		exec("INSERT INTO scripts VALUES(?,?,?)", path, payload, hash[:])
	}
	return filename
}

func TestScriptCacheRules(t *testing.T) {
	filename := makeScriptCache(t, strings.Repeat("1", 64), map[string][]byte{"a": {0, 0, 0, 0}})
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE artifacts(name TEXT PRIMARY KEY, payload BLOB, sha256 BLOB)"); err != nil {
		t.Fatal(err)
	}
	b := []byte("{}")
	h := sha256.Sum256(b)
	for _, name := range []string{"one:v1", "two:a", "two:b", "bad"} {
		if name == "bad" {
			h[0] ^= 1
		}
		if _, err = db.Exec("INSERT INTO artifacts VALUES(?,?,?)", "cn115-catalog-v2:"+name, b, h[:]); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if got, err := a.CachedRule("one"); err != nil || !bytes.Equal(got, b) {
		t.Fatalf("versioned rule: %q %v", got, err)
	}
	if _, err := a.CachedRule("two"); err == nil {
		t.Fatal("accepted ambiguous rule")
	}
	if _, err := a.CachedRule("bad"); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("invalid checksum: %v", err)
	}
	if _, err := a.CachedRule("missing"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("missing rule: %v", err)
	}
}

func TestScriptCacheReadOnly(t *testing.T) {
	source := strings.Repeat("ab", 32)
	expected := []Token{
		{Type: 3, Value: 200, Text: "[test]"},
		{Type: 0, Value: -2}, {Type: 1, Value: 1},
		{Type: 2, Value: int32(math.Float32bits(1.5)), Number: 1.5},
		{Type: 6, Text: strings.Repeat("中", 60)}, {Type: 7, Value: 123},
		{Type: 8, Reference: "name_key"}, {Type: 9, Value: -10},
		{Type: 10, Value: 42, Text: "variable"}, {Type: 127, Value: -1},
	}
	payload := binary.LittleEndian.AppendUint32(nil, uint32(len(expected)))
	var raw []byte
	for _, token := range expected {
		cell := binary.LittleEndian.AppendUint32([]byte{token.Type}, uint32(token.Value))
		payload = append(payload, cell...)
		raw = append(raw, cell...)
		if value := token.Text + token.Reference; value != "" {
			payload = binary.AppendUvarint(payload, uint64(len(value)))
			payload = append(payload, value...)
		}
	}
	path := makeScriptCache(t, source, map[string][]byte{"./A\\b.COS": payload})
	a, err := OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if s := a.Snapshot(); s.Checksum != source || s.FileCount != 1 || s.Format != FormatScriptCache || !a.CanReadFileData() {
		t.Fatalf("invalid snapshot %+v", s)
	}
	if _, err := a.scripts.db.Exec("DELETE FROM scripts"); err == nil {
		t.Fatal("cache opened writable")
	}
	const lookup = "/a/B.cos"
	files := a.Files()
	if files[0].ArchivePath != "A/b.COS" || files[0].Path != "A" || files[0].Name != "b.COS" {
		t.Fatalf("bad entry: %+v", files[0])
	}
	files[0].Name = "edited"
	if f, ok := a.FindFile(lookup); !ok || f.Name != "b.COS" || a.FindFileIndex(lookup) != f.Index {
		t.Fatalf("bad lookup: %+v", f)
	}
	if got, err := a.Tokens(lookup); err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatalf("tokens: %+v, %v", got, err)
	}
	if got, err := a.ReadRaw(lookup); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("raw: %x, %v", got, err)
	}
	if got, err := a.FileRaw(0); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("file raw: %x, %v", got, err)
	}
	if got, err := a.ReadText(lookup); err != nil || !strings.Contains(got, "[test]") || !strings.Contains(got, "variable") {
		t.Fatalf("text: %q, %v", got, err)
	}
	if _, err := a.Tokens("absent"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("absent script: %v", err)
	}
	if _, err := a.FileRaw(-1); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("invalid index: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ReadRaw(lookup); err == nil {
		t.Fatal("read after close succeeded")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
		t.Fatalf("unexpected sidecar files: %v, %v", entries, err)
	}
}

func TestScriptCacheInvalidInput(t *testing.T) {
	source := strings.Repeat("1", 64)
	empty := []byte{0, 0, 0, 0}
	if _, err := OpenScriptCache(filepath.Join(t.TempDir(), "missing.db")); !os.IsNotExist(err) {
		t.Fatalf("missing file: %v", err)
	}
	for _, path := range []string{
		makeScriptCache(t, "wrong", map[string][]byte{"a": empty}),
		makeScriptCache(t, source, map[string][]byte{"A": empty, "./a": empty}),
		makeScriptCache(t, source, map[string][]byte{"../unsafe": empty}),
		makeScriptCache(t, source, nil),
	} {
		if a, err := OpenScriptCache(path); !errors.Is(err, ErrInvalidArchive) {
			a.Close()
			t.Fatalf("bad metadata accepted: %v", err)
		}
	}
	path := makeScriptCache(t, source, map[string][]byte{"a": empty})
	if err := os.WriteFile(path+"-wal", []byte{1}, 0600); err != nil {
		t.Fatal(err)
	}
	if a, err := OpenScriptCache(path); !errors.Is(err, ErrInvalidArchive) {
		a.Close()
		t.Fatalf("accepted cache with pending writes: %v", err)
	}
	if err := os.Remove(path + "-wal"); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE scripts SET sha256=zeroblob(32)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	a, err := OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.ReadRaw("a"); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("bad payload checksum accepted: %v", err)
	}
}

func TestMalformedCachedCells(t *testing.T) {
	for i, payload := range [][]byte{
		nil, {0xff, 0xff, 0xff, 0xff}, {0, 0, 0, 0, 1},
		{1, 0, 0, 0, 3, 0, 0, 0, 0, 128},
		{1, 0, 0, 0, 6, 0, 0, 0, 0, 5, 'a'},
		{1, 0, 0, 0, 8, 0, 0, 0, 0, 1, 0xff},
		{1, 0, 0, 0, 10, 0, 0, 0, 0, 128, 128, 128, 128, 128, 0},
		{2, 0, 0, 0, 3, 0, 0, 0, 0, 4, 'a', 'b', 'c', 'd'},
	} {
		for _, tokens := range []bool{true, false} {
			if _, _, err := decodeCachedScript(payload, tokens); err == nil {
				t.Errorf("malformed payload %d accepted in tokens=%v", i, tokens)
			}
		}
	}
}

// TestScriptCacheAllRows scans an optional checkpointed local cache without
// persisting any scripts or rendering their text.
func TestScriptCacheAllRows(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if filename == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to a checkpointed scripts.db")
	}
	a, err := OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, err := a.scripts.db.Query("SELECT path, payload, sha256 FROM scripts")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var checked, failed, maxCells int
	types := make(map[byte]int)
	for rows.Next() {
		var path string
		var payload, digest []byte
		if err := rows.Scan(&path, &payload, &digest); err != nil {
			t.Fatal(err)
		}
		checked++
		hash := sha256.Sum256(payload)
		if !bytes.Equal(hash[:], digest) {
			t.Fatalf("%s: checksum mismatch", path)
		}
		tokens, _, err := decodeCachedScript(payload, true)
		if err != nil {
			failed++
			if failed <= 10 {
				t.Errorf("%s: %v", path, err)
			}
			continue
		}
		if len(tokens) > maxCells {
			maxCells = len(tokens)
		}
		for _, token := range tokens {
			types[token.Type]++
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if checked != a.FileCount() {
		t.Fatalf("read %d of %d indexed scripts", checked, a.FileCount())
	}
	t.Logf("checked %d, failed %d, largest script %d cells, types %v", checked, failed, maxCells, types)
}
