package characters

import (
	"context"
	"fmt"
)

// A clear can count for more than one quest and need not earn weekly rewards.
// Record the encounter once, even when no relevant quest has been accepted yet.
func (s *Store) RecordLegionQuestClear(ctx context.Context, role int64, source string, content uint16, difficulty byte, run string, quests []uint16) (bool, error) {
	if role <= 0 || source == "" || content < 101 || content > 107 || difficulty > 2 || run == "" {
		return false, fmt.Errorf("invalid legion quest clear")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS legion_quest_clears(
 character_id INTEGER NOT NULL, run TEXT NOT NULL, source TEXT NOT NULL,
 content INTEGER NOT NULL, difficulty INTEGER NOT NULL,
 PRIMARY KEY(character_id,run))`); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO legion_quest_clears(character_id,run,source,content,difficulty)
 SELECT character_id,run,?,content,? FROM legion_entries
 WHERE character_id=? AND run=? AND content=?
 ON CONFLICT(character_id,run) DO NOTHING`, source, difficulty, role, run, content)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		var replay bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM legion_quest_clears
  WHERE character_id=? AND run=? AND source=? AND content=? AND difficulty=?)`,
			role, run, source, content, difficulty).Scan(&replay); err != nil {
			return false, err
		}
		if !replay {
			return false, fmt.Errorf("invalid or conflicting legion quest run")
		}
		return false, nil
	}
	seen := make(map[uint16]bool, len(quests))
	changed := false
	for _, q := range quests {
		if seen[q] {
			continue
		}
		seen[q] = true
		result, err := tx.ExecContext(ctx, `UPDATE quests SET remaining=remaining-1
    WHERE character_id=? AND quest_id=? AND source=? AND status='accepted' AND remaining>0`, role, q, source)
		if err != nil {
			return false, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		changed = changed || n == 1
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return changed, nil
}
