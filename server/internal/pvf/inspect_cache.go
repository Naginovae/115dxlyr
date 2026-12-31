package pvf

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"
)

// OpenInspectionCache accepts a checkpointed CN export as well as a merged
// catalog. Exports can be partially populated and lack the merge's meta table.
// In that case Snapshot().Checksum stays empty. Servers must use OpenScriptCache.
func OpenInspectionCache(filename string) (*Archive, error) {
	return openScriptCache(filename, true)
}

func (c *scriptCache) hasTable(name string) (bool, error) {
	var found bool
	err := c.db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)", name).Scan(&found)
	return found, err
}

// CachedCompiledPaths lists native tables, including ones not yet recognized
// by the game. CachedCompiledTable verifies a table before it is interpreted.
func (a *Archive) CachedCompiledPaths() ([]string, error) {
	if a == nil || a.scripts == nil {
		return nil, fmt.Errorf("expected a script cache")
	}
	if ok, err := a.scripts.hasTable("artifacts"); err != nil || !ok {
		return nil, err
	}
	rows, err := a.scripts.db.Query("SELECT name FROM artifacts WHERE name GLOB ? ORDER BY name", compiledPrefix+"*.ctp")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		paths = append(paths, strings.TrimPrefix(name, compiledPrefix))
	}
	return paths, rows.Err()
}

// VisitCacheEntries streams checksummed payloads from artifacts first, followed
// by scripts, so inspectors can resolve text references in one pass. Each
// payload is valid only during fn. Do not query this archive from inside fn.
func (a *Archive) VisitCacheEntries(fn func(table, name string, payload []byte) error) error {
	if a == nil || a.scripts == nil || fn == nil {
		return fmt.Errorf("expected a script cache and visitor")
	}
	hasArtifacts, err := a.scripts.hasTable("artifacts")
	if err != nil {
		return err
	}
	if hasArtifacts {
		if err := a.scripts.visit("artifacts", "SELECT name,payload,sha256 FROM artifacts", fn); err != nil {
			return err
		}
	}
	return a.scripts.visit("scripts", "SELECT path,payload,sha256 FROM scripts", fn)
}

func (c *scriptCache) visit(table, query string, fn func(string, string, []byte) error) error {
	rows, err := c.db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var payload, digest sql.RawBytes
		if err := rows.Scan(&name, &payload, &digest); err != nil {
			return err
		}
		sum := sha256.Sum256(payload)
		if !bytes.Equal(sum[:], digest) {
			return fmt.Errorf("%w: %s %q checksum mismatch", ErrInvalidArchive, table, name)
		}
		if err := fn(table, name, payload); err != nil {
			return err
		}
	}
	return rows.Err()
}
