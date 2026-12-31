package characters

import (
	"context"
	"database/sql"
	"fmt"
)

type LegionAdmission struct {
	Content uint16
	Week    string
	Limit   uint16
	Resume  *LegionResume
}

func (s *Store) openLegionEntries(ctx context.Context, role int64, content uint16, week string) error {
	if content < 101 || content > 107 || role <= 0 || week == "" {
		return fmt.Errorf("invalid legion entry identity")
	}
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS legion_entries(
 character_id INTEGER NOT NULL, run TEXT NOT NULL, content INTEGER NOT NULL,
 week TEXT NOT NULL, PRIMARY KEY(character_id,run));
 CREATE INDEX IF NOT EXISTS legion_entry_week ON legion_entries(character_id,content,week)`)
	return err
}

func (s *Store) LegionEntryCount(ctx context.Context, role int64, content uint16, week string) (uint16, error) {
	if err := s.openLegionEntries(ctx, role, content, week); err != nil {
		return 0, err
	}
	var n uint16
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM legion_entries WHERE character_id=? AND content=? AND week=?`, role, content, week).Scan(&n)
	return n, err
}

// Count an attempt only at the first playable map. The attempt, carried
// items and fatigue share a transaction and the same replay key.
func (s *Store) ChargeLegionEntry(ctx context.Context, role int64, run string, fatigue uint16, costs []DungeonEntryCost, rule LegionAdmission) (DungeonEntryReceipt, error) {
	if rule.Limit == 0 {
		return DungeonEntryReceipt{}, fmt.Errorf("missing legion entry limit")
	}
	if err := s.openLegionEntries(ctx, role, rule.Content, rule.Week); err != nil {
		return DungeonEntryReceipt{}, err
	}
	return s.chargeDungeonEntry(ctx, role, run, fatigue, costs, &rule)
}

func (a LegionAdmission) reserve(ctx context.Context, tx *sql.Tx, role int64, run string) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO legion_entries(character_id,run,content,week)
 SELECT ?,?,?,? WHERE (SELECT count(*) FROM legion_entries
 WHERE character_id=? AND content=? AND week=?)<?`, role, run, a.Content, a.Week, role, a.Content, a.Week, a.Limit)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return &DungeonEntryDenied{Message: "本周军团入场次数已用完。"}
	}
	if a.Resume != nil {
		return a.Resume.reserve(ctx, tx, role, run, a.Content, a.Week)
	}
	return nil
}
