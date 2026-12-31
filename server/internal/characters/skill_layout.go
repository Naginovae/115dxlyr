package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// SkillLayout stores player-authored placement, not skill grants or levels.
type SkillLayout [2]map[uint16]uint16

func (s *Store) LoadSkillLayout(ctx context.Context, role int64, source string) (SkillLayout, error) {
	var out SkillLayout
	if _, e := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS skill_layout(character_id INTEGER PRIMARY KEY,source TEXT NOT NULL,layout TEXT NOT NULL)`); e != nil {
		return out, e
	}
	var src, raw string
	e := s.db.QueryRowContext(ctx, "SELECT source,layout FROM skill_layout WHERE character_id=?", role).Scan(&src, &raw)
	if e == sql.ErrNoRows {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if src != source {
		return out, fmt.Errorf("skill layout source mismatch")
	}
	e = json.Unmarshal([]byte(raw), &out)
	return out, e
}
func (s *Store) SaveSkillLayout(ctx context.Context, role int64, source string, layout SkillLayout) error {
	if role <= 0 || source == "" {
		return fmt.Errorf("invalid layout owner")
	}
	// Establish the table and validate any existing source receipt.
	if _, err := s.LoadSkillLayout(ctx, role, source); err != nil {
		return err
	}
	return saveSkillLayout(ctx, s.db, role, source, layout)
}

type skillLayoutWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func saveSkillLayout(ctx context.Context, db skillLayoutWriter, role int64, source string, layout SkillLayout) error {
	for _, tree := range layout {
		seen := map[uint16]bool{}
		for id, slot := range tree {
			if id == 0 || slot > 254 || seen[slot] {
				return fmt.Errorf("invalid skill placement")
			}
			seen[slot] = true
		}
	}
	b, e := json.Marshal(layout)
	if e != nil {
		return e
	}
	result, e := db.ExecContext(ctx, `INSERT INTO skill_layout(character_id,source,layout) SELECT id,?,? FROM characters WHERE id=? AND account='local-stage1' ON CONFLICT(character_id) DO UPDATE SET layout=excluded.layout WHERE skill_layout.source=excluded.source`, source, string(b), role)
	if e != nil {
		return e
	}
	n, e := result.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return fmt.Errorf("skill layout owner/source not matched")
	}
	return nil
}
