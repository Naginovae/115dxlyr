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
	PRIMARY KEY(account,season,source))`

type OathWeek567 struct{ Source, Count, XP uint32 }
type OathProgress567 struct {
	XP   uint32
	Week []OathWeek567
}

type oathRows567 interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func oathProgress567(ctx context.Context, q oathRows567, week int64) (OathProgress567, error) {
	var state OathProgress567
	rows, err := q.QueryContext(ctx, `SELECT source,total,week,uses,weekly FROM account_oath_xp567
		WHERE account='local-stage1' AND season=1 ORDER BY source`)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var row OathWeek567
		var w int64
		var total uint32
		if err := rows.Scan(&row.Source, &total, &w, &row.Count, &row.XP); err != nil {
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
	return state, rows.Err()
}

func (s *Store) OathProgress567(ctx context.Context, now time.Time) (OathProgress567, error) {
	if _, err := s.db.ExecContext(ctx, oathXP567Schema); err != nil {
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
	if _, err = tx.ExecContext(ctx, oathXP567Schema); err != nil {
		return zero, Item{}, err
	}
	var level byte
	if err = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&level); err != nil {
		return zero, Item{}, err
	}
	if season.InitialLevel(level) == 0 {
		return zero, Item{}, errors.New("请达到115级后再使用迷雾誓约经验道具。")
	}
	source, gain := season.ItemExperience(item, level)
	if gain == 0 || source == 0 {
		return zero, Item{}, errors.New("该道具不支持增加迷雾誓约经验。")
	}
	week := romeo567Week(now)
	current, err := oathProgress567(ctx, tx, week)
	if err != nil {
		return zero, Item{}, err
	}
	limit := season.MaximumXP()
	if current.XP >= limit {
		return zero, Item{}, errors.New("迷雾誓约已满级，道具已保留。")
	}
	gain = min(gain, limit-current.XP)
	left, err := consumeMedicine(ctx, tx, role, slot, item.ID)
	if err != nil {
		return zero, Item{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO account_oath_xp567(account,season,source,total,week,uses,weekly)
	VALUES('local-stage1',1,?,?,?,1,?) ON CONFLICT(account,season,source) DO UPDATE SET
	total=total+excluded.total,week=excluded.week,
	uses=CASE WHEN week=excluded.week THEN uses+1 ELSE 1 END,
	weekly=CASE WHEN week=excluded.week THEN weekly+excluded.weekly ELSE excluded.weekly END`, source, gain, week, gain)
	if err != nil {
		return zero, Item{}, err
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
