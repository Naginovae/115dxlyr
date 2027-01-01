package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

type TitleAchievement567 struct {
	Quest     uint32
	Remaining uint16
}

const titleAchievementSchema567 = `CREATE TABLE IF NOT EXISTS title_achievement_567(character_id INTEGER NOT NULL REFERENCES characters(id),quest INTEGER NOT NULL,remaining INTEGER NOT NULL CHECK(remaining>=0 AND remaining<=65535),completed_at INTEGER NOT NULL DEFAULT 0,source TEXT NOT NULL,PRIMARY KEY(character_id,quest));CREATE TABLE IF NOT EXISTS title_achievement_seed_567(character_id INTEGER PRIMARY KEY REFERENCES characters(id),source TEXT NOT NULL);`

func (s *Store) titleAchievementTx567(ctx context.Context, tx *sql.Tx, role int64, r catalog.TitleAchievementRules567) error {
	if r.Source == "" || len(r.Counts) == 0 {
		return fmt.Errorf("missing title source")
	}
	var owner bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')", role).Scan(&owner); e != nil || !owner {
		return fmt.Errorf("invalid achievement owner")
	}
	if _, e := tx.ExecContext(ctx, titleAchievementSchema567); e != nil {
		return e
	}
	var src string
	e := tx.QueryRowContext(ctx, "SELECT source FROM title_achievement_seed_567 WHERE character_id=?", role).Scan(&src)
	if e == nil {
		if src != r.Source {
			return fmt.Errorf("achievement source mismatch")
		}
		return nil
	}
	if e != sql.ErrNoRows {
		return e
	}
	// Migrate completed first so stale pending can never reopen a finished quest.
	for _, table := range []string{"legacy_character_title_achievement_completed", "legacy_character_title_achievement"} {
		var has bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name=?)", table).Scan(&has); e != nil {
			return e
		}
		if !has {
			continue
		}
		completed := table == "legacy_character_title_achievement_completed"
		column := "remaining"
		if completed {
			column = "completed_at"
		}
		rows, e := tx.QueryContext(ctx, "SELECT quest_id,"+column+" FROM "+table+" WHERE character_id=?", role)
		if e != nil {
			return e
		}
		type row struct {
			id uint32
			v  int64
		}
		var data []row
		for rows.Next() {
			var x row
			if e = rows.Scan(&x.id, &x.v); e != nil {
				rows.Close()
				return e
			}
			data = append(data, x)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, x := range data {
			limit, ok := r.Counts[x.id]
			if !ok {
				continue
			}
			var remaining uint16
			var at int64
			if completed {
				at = x.v
				if at < 0 {
					return fmt.Errorf("invalid completion timestamp")
				}
			} else {
				if x.v <= 0 || x.v > int64(limit) {
					return fmt.Errorf("invalid legacy achievement progress")
				}
				remaining = uint16(x.v)
			}
			if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO title_achievement_567(character_id,quest,remaining,completed_at,source) VALUES(?,?,?,?,?)", role, x.id, remaining, at, r.Source); e != nil {
				return e
			}
		}
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO title_achievement_seed_567(character_id,source) VALUES(?,?)", role, r.Source)
	return e
}
func (s *Store) TitleAchievements567(ctx context.Context, role int64, r catalog.TitleAchievementRules567) ([]TitleAchievement567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = s.titleAchievementTx567(ctx, tx, role, r); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT quest,remaining,source FROM title_achievement_567 WHERE character_id=? ORDER BY quest", role)
	if e != nil {
		return nil, e
	}
	var out []TitleAchievement567
	for rows.Next() {
		var x TitleAchievement567
		var src string
		if e = rows.Scan(&x.Quest, &x.Remaining, &src); e != nil {
			rows.Close()
			return nil, e
		}
		limit, ok := r.Limit(x.Quest)
		if src != r.Source || !ok || x.Remaining > limit {
			rows.Close()
			return nil, fmt.Errorf("achievement source drift")
		}
		out = append(out, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}

// Completion is a progress receipt, never a grant or inventory mutation.
func (s *Store) TitleAchievementProgress567(ctx context.Context, role int64, r catalog.TitleAchievementRules567, quest, delta uint32, now time.Time, lookup ...func(uint32) (catalog.Item, bool)) (uint16, error) {
	limit, ok := r.Limit(quest)
	if !ok || delta == 0 {
		return 0, fmt.Errorf("unknown title or progress")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = s.titleAchievementTx567(ctx, tx, role, r); e != nil {
		return 0, e
	}
	rem := limit
	var src string
	e = tx.QueryRowContext(ctx, "SELECT remaining,source FROM title_achievement_567 WHERE character_id=? AND quest=?", role, quest).Scan(&rem, &src)
	if e != nil && e != sql.ErrNoRows {
		return 0, e
	}
	if e == nil && (src != r.Source || rem > limit) {
		return 0, fmt.Errorf("achievement source mismatch")
	}
	if rem == 0 {
		return 0, tx.Commit()
	}
	if c, conditional := r.Conditions[quest]; conditional {
		if delta != 1 {
			return 0, fmt.Errorf("invalid condition completion request")
		}
		var itemLookup func(uint32) (catalog.Item, bool)
		if len(lookup) > 0 {
			itemLookup = lookup[0]
		}
		ready, err := titleConditionReady567(ctx, tx, role, c, itemLookup)
		if err != nil {
			return 0, err
		}
		if !ready {
			return rem, tx.Commit()
		}
		rem = 0
	} else {
		rem -= uint16(min(delta, uint32(rem)))
	}
	var at int64
	if rem == 0 {
		at = now.Unix()
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO title_achievement_567(character_id,quest,remaining,completed_at,source) VALUES(?,?,?,?,?) ON CONFLICT(character_id,quest) DO UPDATE SET remaining=excluded.remaining,completed_at=excluded.completed_at WHERE title_achievement_567.source=excluded.source", role, quest, rem, at, r.Source); e != nil {
		return 0, e
	}
	return rem, tx.Commit()
}
