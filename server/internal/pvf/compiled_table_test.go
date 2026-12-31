package pvf

import (
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
)

func sampleCompiledTable() []byte {
	b := make([]byte, 36)
	u32 := func(n uint32) { b = binary.LittleEndian.AppendUint32(b, n) }
	u64 := func(n uint64) { b = binary.LittleEndian.AppendUint64(b, n) }
	name := func() { u64(3); u64(0) }
	ref := func() { name(); u64(1); u64(1) }
	word := func(i int, n int) { binary.LittleEndian.PutUint32(b[4*i:], uint32(n)) }
	word(0, 1)
	word(1, 2)
	name()
	u32(5)
	u64(math.MaxUint64)
	u64(4)
	u64(1)
	u32(4)
	u64(math.Float64bits(1.25))
	u32(2)
	u32(23)
	u64(3)
	u64(6)
	u32(3)
	b = append(b, 9)
	u32(7)
	b = append(b, 1, 2, 3, 4, 5)
	ref()
	name()
	u32(0)
	u64(0)
	u64(0)
	u64(0)
	word(5, len(b)-4)
	ref()
	word(7, len(b)-4)
	return append(b, "\x00[A]中"...)
}

func TestCompiledTable(t *testing.T) {
	raw := sampleCompiledTable()
	v, err := decodeCompiledTable(raw)
	if err != nil {
		t.Fatal(err)
	}
	r := v.Records[0]
	if r.Parent != -1 || r.Name != "[A]" || r.Flags != 5 || r.Cells[0].Number != 1.25 || r.Cells[1].Index != 23 || r.Cells[1].Text != "中" || r.Cells[2].Byte != 9 || r.Cells[3].Opaque[4] != 5 || r.References[0].Records[0] != 1 || v.Records[1].Parent != 0 || v.Columns[0].Records[0] != 1 {
		t.Fatal(v)
	}
	for i := range raw {
		if _, err := decodeCompiledTable(raw[:i]); err == nil {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
	for off, n := range map[int]uint64{36: 99, 56: 2, 64: math.MaxUint64, 84: math.Float64bits(math.NaN()), 154: 2, len(raw) - 15: 2} {
		bad := sampleCompiledTable()
		binary.LittleEndian.PutUint64(bad[off:], n)
		if _, err := decodeCompiledTable(bad); err == nil {
			t.Fatalf("accepted corruption at %d", off)
		}
	}
}

func TestCachedCompiledTable(t *testing.T) {
	file := makeScriptCache(t, strings.Repeat("a", 64), map[string][]byte{"a": {0, 0, 0, 0}})
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE artifacts(name TEXT PRIMARY KEY,payload BLOB,sha256 BLOB)"); err != nil {
		t.Fatal(err)
	}
	data := sampleCompiledTable()
	hash := sha256.Sum256(data)
	for _, name := range []string{"test/a.ctp", "bad.ctp"} {
		if _, err = db.Exec("INSERT INTO artifacts VALUES(?,?,?)", compiledPrefix+name, data, hash[:]); err != nil {
			t.Fatal(err)
		}
		hash[0] ^= 1
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := OpenScriptCache(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if v, err := a.CachedCompiledTable("Test\\A.ctp"); err != nil || v.Path != "test/a.ctp" || len(v.SHA256) != 64 {
		t.Fatal(v, err)
	}
	if _, err := a.CachedCompiledTable("bad.ctp"); !errors.Is(err, ErrInvalidArchive) {
		t.Fatal(err)
	}
	if _, err := a.CachedCompiledTable("missing.ctp"); !errors.Is(err, ErrFileNotFound) {
		t.Fatal(err)
	}
}

func TestCompiledTableMichaela(t *testing.T) {
	path := os.Getenv("DNF_TEST_CTP_CACHE")
	if path == "" {
		t.Skip("requires an offline CTP cache")
	}
	a, err := OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, err := a.scripts.db.Query("SELECT name FROM artifacts WHERE name GLOB ? ORDER BY name", compiledPrefix+"contents/2026/fallensaintmichaela/etc/*.ctp")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, strings.TrimPrefix(name, compiledPrefix))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(names) != 13 {
		t.Fatalf("got %d Michaela tables", len(names))
	}
	total := 0
	for _, name := range names {
		table, err := a.CachedCompiledTable(name)
		if err != nil || len(table.Records) == 0 {
			t.Errorf("%s: %v", name, err)
			continue
		}
		total += len(table.Records)
		t.Logf("%s records=%d columns=%d", name, len(table.Records), len(table.Columns))
	}
	if total != 4367 {
		t.Fatalf("got %d Michaela records", total)
	}
}
