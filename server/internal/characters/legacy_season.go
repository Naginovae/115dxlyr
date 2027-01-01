package characters

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const legacySeasonSchema = `CREATE TABLE IF NOT EXISTS account_oath_legacy567(account TEXT PRIMARY KEY,legacy_account INTEGER NOT NULL,season INTEGER NOT NULL,experience INTEGER NOT NULL CHECK(experience>=0),claimed INTEGER NOT NULL,acquisitions INTEGER NOT NULL,revision INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS account_oath_legacy_week567(account TEXT NOT NULL,season INTEGER NOT NULL,week INTEGER NOT NULL,source INTEGER NOT NULL,source_type INTEGER NOT NULL,client_source INTEGER NOT NULL,count INTEGER NOT NULL,experience INTEGER NOT NULL,bonus INTEGER NOT NULL,PRIMARY KEY(account,season,week,source,source_type,client_source));`

// Import the old season's final authoritative XP once, not the sum of its
// historical credit log. The old GM-set baseline is part of the actual save.
// Credit receipts stay historical in legacy source tables, not reissued.
func (s *Store) RestoreLegacyOath567(ctx context.Context, role int64) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var account string
	if e = tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&account); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, legacySeasonSchema); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_oath_legacy567 WHERE account=?)", account).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return tx.Commit()
	}
	old, e := legacyAccountOwner(ctx, tx, account)
	if e != nil {
		return e
	}
	var xp, claimed, acquisitions, revision uint32
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_season_level')").Scan(&exists); e != nil {
		return e
	}
	if old == 0 || !exists {
		return tx.Commit()
	}
	e = tx.QueryRowContext(ctx, "SELECT experience,claimed_rewards,acquisitions,revision FROM legacy_account_season_level WHERE account_id=? AND season=1", old).Scan(&xp, &claimed, &acquisitions, &revision)
	if e == sql.ErrNoRows {
		return tx.Commit()
	}
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO account_oath_legacy567 VALUES(?,?,1,?,?,?,?)", account, old, xp, claimed, acquisitions, revision); e != nil {
		return e
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_season_week')").Scan(&exists); e != nil {
		return e
	}
	if exists {
		rows, e := tx.QueryContext(ctx, "SELECT week,source_id,source_type,client_source,count,experience,bonus_experience FROM legacy_account_season_week WHERE account_id=? AND season=1", old)
		if e != nil {
			return e
		}
		type w struct {
			week                                   string
			source, kind, client, count, xp, bonus uint32
		}
		var history []w
		for rows.Next() {
			var v w
			if e = rows.Scan(&v.week, &v.source, &v.kind, &v.client, &v.count, &v.xp, &v.bonus); e != nil {
				rows.Close()
				return e
			}
			if v.source == 0 || v.kind > 255 || v.client > 255 || v.count == 0 {
				rows.Close()
				return fmt.Errorf("invalid legacy weekly season source")
			}
			history = append(history, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range history {
			t, e := time.ParseInLocation("2006-01-02", v.week, time.FixedZone("CN", 8*3600))
			if e != nil || t.Weekday() != time.Thursday {
				return fmt.Errorf("invalid legacy season week")
			}
			week := romeo567Week(t.Add(6 * time.Hour))
			if _, e = tx.ExecContext(ctx, "INSERT INTO account_oath_legacy_week567 VALUES(?,1,?,?,?,?,?,?,?)", account, week, v.source, v.kind, v.client, v.count, v.xp, v.bonus); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}
func applyLegacyOath567(ctx context.Context, q oathRows567, week int64, state *OathProgress567) error {
	rows, e := q.QueryContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='account_oath_legacy567')")
	if e != nil {
		return e
	}
	var exists bool
	if rows.Next() {
		e = rows.Scan(&exists)
	}
	rows.Close()
	if e != nil || !exists {
		return e
	}
	rows, e = q.QueryContext(ctx, "SELECT experience,claimed FROM account_oath_legacy567 WHERE account='local-stage1' AND season=1")
	if e != nil {
		return e
	}
	if rows.Next() {
		var xp uint32
		if e = rows.Scan(&xp, &state.Claimed); e != nil {
			rows.Close()
			return e
		}
		if xp > ^uint32(0)-state.XP {
			rows.Close()
			return fmt.Errorf("invalid combined season experience")
		}
		state.XP += xp
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	rows, e = q.QueryContext(ctx, "SELECT source,source_type,client_source,count,experience FROM account_oath_legacy_week567 WHERE account='local-stage1' AND season=1 AND week=? ORDER BY source,source_type,client_source", week)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var v OathWeek567
		if e = rows.Scan(&v.Source, &v.SourceType, &v.ClientSource, &v.Count, &v.XP); e != nil {
			return e
		}
		if e = mergeOathWeek567(state, v); e != nil {
			return e
		}
	}
	return rows.Err()
}
