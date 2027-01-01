package characters

import (
	"context"
	"database/sql"
	"fmt"
)

// Source-derived current 56.7.15 type-4 CTP hashes:
// symbolemblemresonancesystem.ctp ae7dc376cd3a57b70e014bbc35cda549d13f3ae413915fb27fdcc80c5e2acd2d
// symbolemblemsystem.ctp 445d7432c6221387720af78eeb34a26a71a50d58c71e9b3069561b757a12bfdf
// Their combined legacy rules hash is byte-for-byte identical. All five
// colors have the same cumulative fame chart; no equipment/attribute rewrite.
const SymbolRulesHash567 = "8d0dae5be17dbf9eea57b98c404243e42e5eca0a57448d0ac3d0b16b894c3263"

var symbolFame567 = [][]uint32{{12, 24, 36, 48, 60}, {78, 96, 114, 132, 150}, {175, 200, 225, 250, 275}, {300}}

type SymbolResonance567 struct {
	Symbols  [15]byte
	Fame     uint32
	Revision uint64
	Board    []byte
}

func SymbolFame567(b []byte) (uint32, error) {
	if len(b) != 15 {
		return 0, fmt.Errorf("symbol state length")
	}
	var total uint32
	for i := 0; i < 5; i++ {
		g, l := b[3*i+1], b[3*i+2]
		if b[i*3] != byte(i) || int(g) >= len(symbolFame567) || l == 0 || int(l) > len(symbolFame567[g]) {
			return 0, fmt.Errorf("invalid symbol state")
		}
		total += symbolFame567[g][l-1]
	}
	return total, nil
}
func (s *Store) RestoreSymbols567(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS symbol_resonance_567(character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,revision INTEGER NOT NULL,rules_hash TEXT NOT NULL,symbols BLOB NOT NULL,board BLOB NOT NULL); CREATE TABLE IF NOT EXISTS symbol_resonance_migration_567(singleton INTEGER PRIMARY KEY CHECK(singleton=1));`); e != nil {
		return e
	}
	var done bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM symbol_resonance_migration_567)").Scan(&done); e != nil {
		return e
	}
	if done {
		return tx.Commit()
	}
	var old bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_character_emblem_resonance')").Scan(&old); e != nil {
		return e
	}
	if old {
		rows, e := tx.QueryContext(ctx, "SELECT l.character_id,l.revision,l.rules_hash,l.symbols,l.board FROM legacy_character_emblem_resonance l JOIN characters c ON c.id=l.character_id WHERE c.account<>'' AND c.account NOT LIKE 'deleted:%'")
		if e != nil {
			return e
		}
		type record struct {
			id, rev        int64
			hash           string
			symbols, board []byte
		}
		var r []record
		for rows.Next() {
			var v record
			if e = rows.Scan(&v.id, &v.rev, &v.hash, &v.symbols, &v.board); e != nil {
				rows.Close()
				return e
			}
			if v.hash == SymbolRulesHash567 && v.rev >= 0 && len(v.board) == 136 {
				if _, e = SymbolFame567(v.symbols); e == nil {
					r = append(r, v)
				}
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range r {
			if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO symbol_resonance_567 VALUES(?,?,?,?,?)", v.id, v.rev, v.hash, v.symbols, v.board); e != nil {
				return e
			}
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO symbol_resonance_migration_567 VALUES(1)"); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) Symbols567(ctx context.Context, id int64) (SymbolResonance567, bool, error) {
	var out SymbolResonance567
	var b []byte
	var hash string
	e := s.db.QueryRowContext(ctx, "SELECT x.revision,x.rules_hash,x.symbols,x.board FROM symbol_resonance_567 x JOIN characters c ON c.id=x.character_id WHERE c.id=? AND c.account='local-stage1'", id).Scan(&out.Revision, &hash, &b, &out.Board)
	if e == sql.ErrNoRows {
		return out, false, nil
	}
	if e != nil {
		return out, false, e
	}
	if hash != SymbolRulesHash567 || len(out.Board) != 136 {
		return out, false, fmt.Errorf("symbol source mismatch")
	}
	out.Fame, e = SymbolFame567(b)
	if e != nil {
		return out, false, e
	}
	copy(out.Symbols[:], b)
	return out, true, nil
}
