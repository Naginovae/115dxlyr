package characters

import (
	"context"
	"fmt"
)

// C1532 reports increments for individual skill hints. These counters
// are separate from the C495 UI guide bitmap, learned ranks and VP.
const skillGuidesTable = `CREATE TABLE IF NOT EXISTS character_skill_guide(
    character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    skill INTEGER NOT NULL CHECK(skill BETWEEN 0 AND 65535),
    shown INTEGER NOT NULL CHECK(shown BETWEEN 1 AND 5),
    PRIMARY KEY(character_id,skill)) WITHOUT ROWID`

func (s *Store) SkillGuides(ctx context.Context, role int64) (map[uint16]byte, error) {
	if role <= 0 {
		return nil, fmt.Errorf("invalid skill guide owner")
	}
	if _, err := s.db.ExecContext(ctx, skillGuidesTable); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT g.skill,g.shown FROM character_skill_guide g
        JOIN characters c ON c.id=g.character_id WHERE g.character_id=? AND c.account='local-stage1'`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[uint16]byte{}
	for rows.Next() {
		var id uint16
		var count byte
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		result[id] = count
	}
	return result, rows.Err()
}

func (s *Store) RecordSkillGuides(ctx context.Context, role int64, increments map[uint16]byte) error {
	if role <= 0 || len(increments) == 0 || len(increments) > 255 {
		return fmt.Errorf("invalid skill guide update")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, skillGuidesTable); err != nil {
		return err
	}
	var owned bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')", role).Scan(&owned); err != nil {
		return err
	}
	if !owned {
		return fmt.Errorf("unknown skill guide owner")
	}
	for id, n := range increments {
		if n == 0 {
			return fmt.Errorf("empty skill guide increment")
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO character_skill_guide(character_id,skill,shown) VALUES(?,?,min(5,?))
            ON CONFLICT(character_id,skill) DO UPDATE SET shown=min(5,shown+excluded.shown)`, role, id, n); err != nil {
			return err
		}
	}
	var n int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM character_skill_guide WHERE character_id=?", role).Scan(&n); err != nil {
		return err
	}
	if n > 255 {
		return fmt.Errorf("skill guide capacity exceeded")
	}
	return tx.Commit()
}
