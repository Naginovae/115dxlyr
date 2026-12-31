package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrSeasonQuota567 = errors.New("seasonal account purchase limit reached")

type SeasonQuota567 struct {
	Commodity, Limit uint32
	Period           string
}

func (s *Store) OpenSeasonQuota567(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS season_quota567 (
 account TEXT NOT NULL, commodity INTEGER NOT NULL, period TEXT NOT NULL,
 spent INTEGER NOT NULL, PRIMARY KEY(account,commodity,period))`)
	return err
}

// All limited 56.7 season products carry [not stackable buy]. The quota,
// item placement and debit must commit or roll back as a single operation.
func (q SeasonQuota567) reserve(ctx context.Context, tx *sql.Tx, role int64, count uint32) error {
	if count != 1 {
		return fmt.Errorf("invalid shop quantity for limited product")
	}
	return q.reserveUnits(ctx, tx, role, count)
}

// Event exchanges support multiple units per C21, unlike the cash shop.
func (q SeasonQuota567) reserveUnits(ctx context.Context, tx *sql.Tx, role int64, count uint32) error {
	if count == 0 || q.Limit == 0 || q.Commodity == 0 || q.Period == "" {
		return fmt.Errorf("invalid shop quantity for limited product")
	}
	if count > q.Limit {
		return ErrSeasonQuota567
	}
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO season_quota567(account,commodity,period,spent)
 VALUES(?,?,?,?) ON CONFLICT(account,commodity,period)
 DO UPDATE SET spent=spent+excluded.spent WHERE spent+excluded.spent<=?`, account, q.Commodity, q.Period, count, q.Limit)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrSeasonQuota567
	}
	return nil
}
