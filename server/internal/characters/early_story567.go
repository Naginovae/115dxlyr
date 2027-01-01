package characters

import (
	"context"
	"fmt"
)

// Recheck the exact previous/target quest and XP under the write lock. No
// quest rows or reward items are ever created, completed, or skipped.
func (s *Store) RepairEarlyStoryXP567(ctx context.Context, role int64, source string, previous, target uint16, expected, minimum uint64, levelFor func(uint64) byte) (uint64, bool, error) {
	if previous == 0 || target == 0 || minimum <= expected {
		return expected, false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return expected, false, err
	}
	defer tx.Rollback()
	var now uint64
	if err = tx.QueryRowContext(ctx, `SELECT e.total FROM experience e JOIN characters c ON c.id=e.character_id WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&now); err != nil {
		return expected, false, err
	}
	if now != expected {
		return now, false, nil
	}
	var completed, blocked int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM quests WHERE character_id=? AND source=? AND quest_id=? AND status='completed'`, role, source, previous).Scan(&completed); err != nil {
		return now, false, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM quests WHERE character_id=? AND source=? AND quest_id=? AND status IN ('accepted','completed')`, role, source, target).Scan(&blocked); err != nil {
		return now, false, err
	}
	if completed != 1 || blocked != 0 {
		return now, false, nil
	}
	key := fmt.Sprintf("early-story-handoff567:%d:%d:%d", role, previous, target)
	xp, applied, err := addExperienceTx(ctx, tx, role, key, minimum-now, levelFor)
	if err != nil {
		return now, false, err
	}
	return xp, applied, tx.Commit()
}
