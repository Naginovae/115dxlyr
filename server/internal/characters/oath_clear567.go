package characters

import (
	"context"
	"fmt"
	"time"
)

const oathClearSchema567 = "CREATE TABLE IF NOT EXISTS account_oath_clear567(account TEXT NOT NULL, kind INTEGER NOT NULL, run TEXT NOT NULL, source INTEGER NOT NULL, source_type INTEGER NOT NULL, week INTEGER NOT NULL, xp INTEGER NOT NULL CHECK(xp>0), PRIMARY KEY(account,kind,run)); CREATE INDEX IF NOT EXISTS account_oath_clear_week567 ON account_oath_clear567(account,week,source_type,source)"

func (s *Store) CreditOathClear567(ctx context.Context, role int64, kind, source, sourceType, xp uint32, run string, now time.Time) (bool, error) {
	if role <= 0 || kind < 1 || kind > 4 || source == 0 || sourceType < 1 || sourceType > 4 || xp == 0 || run == "" || len(run) > 256 {
		return false, fmt.Errorf("invalid season clear credit")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err = ensureOathXP567(ctx, tx); err != nil {
		return false, err
	}
	var account string
	if err = tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&account); err != nil {
		return false, err
	}
	week := romeo567Week(now)
	result, err := tx.ExecContext(ctx, "INSERT INTO account_oath_clear567 VALUES(?,?,?,?,?,?,?) ON CONFLICT(account,kind,run) DO NOTHING", account, kind, run, source, sourceType, week, xp)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if count == 0 {
		var savedSource, savedType uint32
		err = tx.QueryRowContext(ctx, "SELECT source,source_type FROM account_oath_clear567 WHERE account=? AND kind=? AND run=?", account, kind, run).Scan(&savedSource, &savedType)
		if err != nil {
			return false, err
		}
		if savedSource != source || savedType != sourceType {
			return false, fmt.Errorf("season clear run identity conflict")
		}
	} else if _, err = oathProgress567(ctx, tx, week); err != nil {
		return false, err
	}
	return count == 1, tx.Commit()
}

func applyOathClear567(ctx context.Context, q oathRows567, week int64, state *OathProgress567) error {
	var total uint64
	rows, err := q.QueryContext(ctx, "SELECT coalesce(sum(xp),0) FROM account_oath_clear567 WHERE account='local-stage1'")
	if err != nil {
		return err
	}
	if rows.Next() {
		err = rows.Scan(&total)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	if total > uint64(^uint32(0)-state.XP) {
		return fmt.Errorf("season clear experience overflow")
	}
	state.XP += uint32(total)
	rows, err = q.QueryContext(ctx, "SELECT source,source_type,count(*),sum(xp) FROM account_oath_clear567 WHERE account='local-stage1' AND week=? GROUP BY source_type,source ORDER BY source_type,source", week)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var row OathWeek567
		if err = rows.Scan(&row.Source, &row.SourceType, &row.Count, &row.XP); err != nil {
			return err
		}
		if err = mergeOathWeek567(state, row); err != nil {
			return err
		}
	}
	return rows.Err()
}

func mergeOathWeek567(state *OathProgress567, row OathWeek567) error {
	for i, prior := range state.Week {
		if prior.Source != row.Source || prior.SourceType != row.SourceType || prior.ClientSource != row.ClientSource {
			continue
		}
		if row.Count > ^uint32(0)-prior.Count || row.XP > ^uint32(0)-prior.XP {
			return fmt.Errorf("season week overflow")
		}
		state.Week[i].Count += row.Count
		state.Week[i].XP += row.XP
		return nil
	}
	state.Week = append(state.Week, row)
	return nil
}
