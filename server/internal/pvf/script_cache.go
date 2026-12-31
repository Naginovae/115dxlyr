package pvf

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

const FormatScriptCache ArchiveFormat = "sqlite_scripts"

type scriptCache struct {
	db    *sql.DB
	query *sql.Stmt
	keys  []string
}

// OpenScriptCache opens an offline, checkpointed SQLite catalog. It indexes
// paths only (File.Size is unknown), then reads scripts on demand. The source
// ID identifies the merged catalog and is not a checksum of a client archive.
func OpenScriptCache(filename string) (*Archive, error) {
	return openScriptCache(filename, false)
}

func openScriptCache(filename string, inspection bool) (*Archive, error) {
	abs, err := filepath.Abs(filename)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a script database", ErrInvalidArchive)
	}
	// immutable=1 never creates sidecars and ignores a WAL. Avoid silently
	// serving an old snapshot when a writer has not finished checkpointing.
	for _, suffix := range []string{"-wal", "-journal"} {
		sidecar, err := os.Stat(abs + suffix)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err == nil && sidecar.Size() > 0 {
			return nil, fmt.Errorf("%w: script cache has a nonempty %s file", ErrInvalidArchive, suffix)
		}
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&immutable=1"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	cache := &scriptCache{db: db}
	a := &Archive{
		scripts: cache, format: FormatScriptCache,
		snapshot: Snapshot{Path: abs, Size: info.Size(), LoadedAt: time.Now().UTC()}}
	if err := a.indexScripts(inspection); err != nil {
		a.Close()
		return nil, fmt.Errorf("%w: script cache: %w", ErrInvalidArchive, err)
	}
	return a, nil
}

func (a *Archive) indexScripts(inspection bool) error {
	c := a.scripts
	hasMeta := true
	if inspection {
		var err error
		hasMeta, err = c.hasTable("meta")
		if err != nil {
			return err
		}
	}
	if hasMeta {
		if err := c.db.QueryRow("SELECT value FROM meta WHERE key='source'").Scan(&a.snapshot.Checksum); err != nil {
			return err
		}
		if b, err := hex.DecodeString(a.snapshot.Checksum); err != nil || len(b) != sha256.Size {
			return fmt.Errorf("invalid meta.source")
		}
	}
	var count int
	if err := c.db.QueryRow("SELECT count(*) FROM scripts").Scan(&count); err != nil {
		return err
	}
	if count == 0 && !inspection {
		return fmt.Errorf("no script rows")
	}
	a.files = make([]File, 0, count)
	c.keys = make([]string, 0, count)
	a.pathIdx = make(map[string]int, count)
	var err error
	c.query, err = c.db.Prepare("SELECT payload,sha256 FROM scripts WHERE path=?")
	if err != nil {
		return err
	}
	rows, err := c.db.Query("SELECT path FROM scripts ORDER BY path")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var stored string
		if err := rows.Scan(&stored); err != nil {
			return err
		}
		name := normalizePath(stored)
		if name == "" || name == ".." || strings.HasPrefix(name, "../") || strings.ContainsRune(name, 0) {
			return fmt.Errorf("invalid path %q", stored)
		}
		key := strings.ToLower(name)
		if _, exists := a.pathIdx[key]; exists {
			return fmt.Errorf("duplicate normalized path %q", name)
		}
		dir, base := path.Split(name)
		index := len(a.files)
		a.pathIdx[key] = index
		a.files = append(a.files, File{Index: index, Path: strings.TrimSuffix(dir, "/"), Name: base, ArchivePath: name, DataType: 1})
		c.keys = append(c.keys, stored)
	}
	return rows.Err()
}

// Close releases an optional SQLite reader. Ordinary in-memory archives need
// no cleanup.
func (a *Archive) Close() error {
	if a == nil || a.scripts == nil {
		return nil
	}
	if a.scripts.query != nil {
		a.scripts.query.Close()
	}
	return a.scripts.db.Close()
}

// CachedRule reads a named JSON rule from the same offline store. The
// optional suffix identifies the build of a rule. Never pick among two
// variants implicitly, or silently accept a damaged rule.
func (a *Archive) CachedRule(name string) ([]byte, error) {
	if a.scripts == nil || name == "" {
		return nil, fmt.Errorf("expected a script cache and rule name")
	}
	key := "cn115-catalog-v2:" + name
	rows, err := a.scripts.db.Query("SELECT payload,sha256 FROM artifacts WHERE name=? OR instr(name,?)=1 LIMIT 2", key, key+":")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var payload, digest []byte
	for rows.Next() {
		if payload != nil {
			return nil, fmt.Errorf("ambiguous cached rule %q", name)
		}
		if err := rows.Scan(&payload, &digest); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if payload == nil {
		return nil, fmt.Errorf("%w: rule %q", ErrFileNotFound, name)
	}
	hash := sha256.Sum256(payload)
	if !bytes.Equal(hash[:], digest) {
		return nil, fmt.Errorf("%w: rule %q checksum mismatch", ErrInvalidArchive, name)
	}
	return payload, nil
}

func (c *scriptCache) read(index int, wantTokens bool) ([]Token, []byte, error) {
	if index < 0 || index >= len(c.keys) {
		return nil, nil, fmt.Errorf("%w: file index %d", ErrFileNotFound, index)
	}
	name := c.keys[index]
	var payload, digest []byte
	if err := c.query.QueryRow(name).Scan(&payload, &digest); err != nil {
		return nil, nil, fmt.Errorf("script %q: %w", name, err)
	}
	hash := sha256.Sum256(payload)
	if !bytes.Equal(hash[:], digest) {
		return nil, nil, fmt.Errorf("%w: script %q checksum mismatch", ErrInvalidArchive, name)
	}
	tokens, raw, err := decodeCachedScript(payload, wantTokens)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: script %q: %w", ErrInvalidArchive, name, err)
	}
	return tokens, raw, nil
}

// Each record has a 5-byte cell followed by a .NET length-prefixed UTF-8
// string for textual types. Raw script digests cover just the original cells.
func decodeCachedScript(payload []byte, wantTokens bool) ([]Token, []byte, error) {
	if len(payload) < 4 {
		return nil, nil, fmt.Errorf("missing cell count")
	}
	n := uint64(binary.LittleEndian.Uint32(payload))
	payload = payload[4:]
	if n > uint64(len(payload)/5) || n > 4<<20 {
		return nil, nil, fmt.Errorf("invalid cell count %d", n)
	}
	var tokens []Token
	var raw []byte
	if wantTokens {
		tokens = make([]Token, int(n))
	} else {
		raw = make([]byte, int(n)*5)
	}
	for i := 0; i < int(n); i++ {
		if len(payload) < 5 {
			return nil, nil, fmt.Errorf("short cell %d", i)
		}
		t := Token{Type: payload[0], Value: int32(binary.LittleEndian.Uint32(payload[1:5]))}
		if !wantTokens {
			copy(raw[5*i:], payload[:5])
		}
		payload = payload[5:]
		switch t.Type {
		case 2:
			t.Number = math.Float32frombits(uint32(t.Value))
		case 3, 6, 8, 10:
			l, k := binary.Uvarint(payload)
			if k <= 0 || k > 5 || l > math.MaxInt32 || l > uint64(len(payload)-k) {
				return nil, nil, fmt.Errorf("invalid string length at cell %d", i)
			}
			v := payload[k : k+int(l)]
			if !utf8.Valid(v) {
				return nil, nil, fmt.Errorf("invalid UTF-8 at cell %d", i)
			}
			if wantTokens {
				if t.Type == 8 {
					t.Reference = string(v)
				} else {
					t.Text = string(v)
				}
			}
			payload = payload[k+int(l):]
		}
		if wantTokens {
			tokens[i] = t
		}
	}
	if len(payload) != 0 {
		return nil, nil, fmt.Errorf("unexpected %d trailing bytes", len(payload))
	}
	return tokens, raw, nil
}

func cachedScriptText(tokens []Token) string {
	var text strings.Builder
	for _, t := range tokens {
		switch t.Type {
		case 0, 1:
			fmt.Fprintf(&text, "%d ", t.Value)
		case 2:
			fmt.Fprintf(&text, "%g ", t.Number)
		case 3:
			text.WriteString("\n" + t.Text + "\n")
		case 5, 7:
			fmt.Fprintf(&text, "\n{%d=``}", t.Type)
		case 6:
			fmt.Fprintf(&text, "`%s` ", t.Text)
		case 8:
			text.WriteString(t.Reference + " ")
		case 10:
			text.WriteString(t.Text + " ")
		}
	}
	return text.String()
}
