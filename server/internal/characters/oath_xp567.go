package characters

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"dnflocal/internal/catalog"
)

// A season's lifetime total is the sum of its sources. Keep the weekly
// counters separately so a Thursday reset never erases earned experience.
const oathXP567Schema = `CREATE TABLE IF NOT EXISTS account_oath_xp567(
	account TEXT NOT NULL, season INTEGER NOT NULL, source INTEGER NOT NULL,
	total INTEGER NOT NULL CHECK(total>0), week INTEGER NOT NULL,
	uses INTEGER NOT NULL CHECK(uses>0), weekly INTEGER NOT NULL CHECK(weekly>0 AND weekly<=total),
	source_type INTEGER NOT NULL DEFAULT 6, PRIMARY KEY(account,season,source))`

type OathWeek567 struct {
	Source, Count, XP, SourceType uint32
	ClientSource                  byte
}
type OathProgress567 struct {
	XP, Claimed, Acquisitions uint32
	Week                      []OathWeek567
	History                   []OathHistory567
}

type oathRows567 interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Existing saves contain only etc-source rows, so the default preserves them.
func ensureOathXP567(ctx context.Context, q oathRows567) error {
	if _, err := q.ExecContext(ctx, oathXP567Schema+";"+oathClearSchema567); err != nil {
		return err
	}
	rows, err := q.QueryContext(ctx, `PRAGMA table_info(account_oath_xp567)`)
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var def any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "source_type" {
			found = true
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if !found {
		_, err = q.ExecContext(ctx, `ALTER TABLE account_oath_xp567 ADD COLUMN source_type INTEGER NOT NULL DEFAULT 6`)
	}
	return err
}

func oathProgress567(ctx context.Context, q oathRows567, week int64) (OathProgress567, error) {
	var state OathProgress567
	rows, err := q.QueryContext(ctx, `SELECT source,total,week,uses,weekly,source_type FROM account_oath_xp567
		WHERE account='local-stage1' AND season=1 ORDER BY source`)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var row OathWeek567
		var w int64
		var total uint32
		if err := rows.Scan(&row.Source, &total, &w, &row.Count, &row.XP, &row.SourceType); err != nil {
			return state, err
		}
		if total > ^uint32(0)-state.XP {
			return state, errors.New("invalid oath experience total")
		}
		state.XP += total
		if w == week {
			state.Week = append(state.Week, row)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return state, err
	}
	err = applyOathClear567(ctx, q, week, &state)
	if err == nil {
		err = applyLegacyOath567(ctx, q, week, &state)
	}
	if err == nil {
		err = readOathClaimState567(ctx, q, &state)
	}
	return state, err
}

func (s *Store) OathProgress567(ctx context.Context, now time.Time) (OathProgress567, error) {
	if err := ensureOathXP567(ctx, s.db); err != nil {
		return OathProgress567{}, err
	}
	return oathProgress567(ctx, s.db, romeo567Week(now))
}

// Credit and consumption share one transaction. A moved item, an unsupported
// script or an already capped account must never spend a use.
func (s *Store) UseOathXP567(ctx context.Context, role int64, slot uint16, item catalog.Item, season catalog.OathSeason567, now time.Time) (OathProgress567, Item, error) {
	var zero OathProgress567
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return zero, Item{}, err
	}
	defer tx.Rollback()
	if err = ensureOathXP567(ctx, tx); err != nil {
		return zero, Item{}, err
	}
	var level byte
	if err = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&level); err != nil {
		return zero, Item{}, err
	}
	if season.InitialLevel(level) == 0 {
		return zero, Item{}, errors.New("请达到115级后再使用迷雾誓约经验道具。")
	}
	rule := season.ExperienceRule(item.ID, level)
	source := rule.Source
	if rule.XP == 0 || source == 0 {
		return zero, Item{}, errors.New("该道具不支持增加迷雾誓约经验。")
	}
	week := romeo567Week(now)
	current, err := oathProgress567(ctx, tx, week)
	if err != nil {
		return zero, Item{}, err
	}
	var weekly uint64
	for _, row := range current.Week {
		if row.SourceType == rule.SourceType {
			weekly += uint64(row.XP)
		}
	}
	gain := rule.Gain(weekly)
	limit := season.MaximumXP()
	if !rule.Uncapped() {
		if current.XP >= limit {
			return zero, Item{}, errors.New("誓约等级经验已满。")
		}
		gain = min(gain, limit-current.XP)
	}
	if gain == 0 || gain > ^uint32(0)-current.XP {
		return zero, Item{}, errors.New("誓约经验无效或超出存储上限。")
	}
	left, err := consumeMedicine(ctx, tx, role, slot, item.ID)
	if err != nil {
		return zero, Item{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO account_oath_xp567(account,season,source,total,week,uses,weekly,source_type)
	VALUES('local-stage1',1,?,?,?,1,?,?) ON CONFLICT(account,season,source) DO UPDATE SET
	total=total+excluded.total,week=excluded.week,
	uses=CASE WHEN week=excluded.week THEN uses+1 ELSE 1 END,
	weekly=CASE WHEN week=excluded.week THEN weekly+excluded.weekly ELSE excluded.weekly END WHERE source_type=excluded.source_type`, source, gain, week, gain, rule.SourceType)
	if err != nil {
		return zero, Item{}, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return zero, Item{}, errors.New("誓约经验来源类型不匹配。")
	}
	next, err := oathProgress567(ctx, tx, week)
	if err != nil {
		return zero, Item{}, err
	}
	if next.XP != current.XP+gain {
		return zero, Item{}, errors.New("迷雾誓约经验保存失败，道具已保留。")
	}
	if err = tx.Commit(); err != nil {
		return zero, Item{}, err
	}
	return next, left, nil
}
