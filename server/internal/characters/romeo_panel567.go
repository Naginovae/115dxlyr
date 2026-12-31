package characters

import (
	"context"
	"fmt"
	"time"
)

// RomeoPanel567 indexes the seven LightSpec entries by their PVF spec ID.
// The last three share a lifetime counter, each capped at its own goal.
type RomeoPanel567 struct {
	Active   bool
	Progress [len(romeo567Goals)]uint16
	Claimed  [len(romeo567Goals)]bool
}

// romeoCounts567 returns this week's four tasks, this week's contribution
// and all contributions through the requested week. Before the first clear
// the progress table may not exist. Opening the panel never creates it.
func (s *Store) romeoCounts567(ctx context.Context, role, week int64) ([6]int, error) {
	var n [6]int
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM sqlite_schema WHERE type='table' AND name='romeo567_progress')
 FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&exists)
	if err != nil || !exists {
		return n, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT
 COALESCE(SUM(p.n) FILTER(WHERE p.spec=0 AND p.week=?1 AND p.owner=0),0),
 COALESCE(SUM(p.n) FILTER(WHERE p.spec=1 AND p.week=?1 AND p.owner=c.id),0),
 COALESCE(SUM(p.n) FILTER(WHERE p.spec=2 AND p.week=?1 AND p.owner=c.id),0),
 COALESCE(SUM(p.n) FILTER(WHERE p.spec=3 AND p.week=?1 AND p.owner=c.id),0),
 COALESCE(SUM(p.n) FILTER(WHERE p.spec=4 AND p.week=?1 AND p.owner=0),0),
 COALESCE(SUM(p.n) FILTER(WHERE p.spec=4 AND p.owner=0),0)
 FROM characters c LEFT JOIN romeo567_progress p ON p.account=c.account AND p.week<=?1 AND p.owner IN (0,c.id)
 WHERE c.id=?2 AND c.account='local-stage1' GROUP BY c.id`, week, role).Scan(&n[0], &n[1], &n[2], &n[3], &n[4], &n[5])
	return n, err
}

// RomeoPanel567 is a read-only view. RecordRomeo567 commits each completed
// counter and the corresponding mail in a single transaction. Reading a
// completed entry remains safe even after the player emptied the mailbox.
func (s *Store) RomeoPanel567(ctx context.Context, role int64, at time.Time) (RomeoPanel567, error) {
	var panel RomeoPanel567
	if role <= 0 || at.Unix() <= 0 {
		return panel, fmt.Errorf("invalid Romeo panel request")
	}
	if !romeo567Active(at) {
		return panel, nil
	}
	n, err := s.romeoCounts567(ctx, role, romeo567Week(at))
	if err != nil {
		return panel, err
	}
	panel.Active = true
	for i, goal := range romeo567Goals {
		count := n[5]
		if i < 4 {
			count = n[i]
		}
		if count < 0 {
			return RomeoPanel567{}, fmt.Errorf("negative Romeo progress for spec %d", i)
		}
		panel.Progress[i] = uint16(min(count, goal))
		panel.Claimed[i] = count >= goal
	}
	return panel, nil
}
