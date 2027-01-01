package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"strings"
	"time"
)

const cashQuotaSchema = `CREATE TABLE IF NOT EXISTS cash_native_limit(account TEXT NOT NULL,scope_character INTEGER NOT NULL,commodity INTEGER NOT NULL,window_key TEXT NOT NULL,quantity INTEGER NOT NULL CHECK(quantity>=0),PRIMARY KEY(account,scope_character,commodity,window_key));
CREATE TABLE IF NOT EXISTS cash_native_limit_import(account TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS cash_native_purchase_receipt(account TEXT NOT NULL,role INTEGER NOT NULL,origin TEXT NOT NULL,payload BLOB NOT NULL,result TEXT NOT NULL,balance INTEGER NOT NULL,PRIMARY KEY(account,role,origin));`

type NativeCashQuota struct {
	Commodity, Maximum, Packs uint32
	AccountWide               bool
	Window                    string
}

func (s *Store) RestoreLegacyCashLimits(ctx context.Context, role int64, rules map[uint32]catalog.CashLimitRule) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var account string
	if e = tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&account); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, cashQuotaSchema); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM cash_native_limit_import WHERE account=?)", account).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return tx.Commit()
	}
	old, e := legacyAccountOwner(ctx, tx, account)
	if e != nil {
		return e
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_shop_purchase_limit')").Scan(&exists); e != nil {
		return e
	}
	if exists && old != 0 {
		rows, e := tx.QueryContext(ctx, "SELECT scope_character,commodity,window_key,quantity FROM legacy_shop_purchase_limit WHERE account_id=?", old)
		if e != nil {
			return e
		}
		type limit struct {
			scope               int64
			commodity, quantity uint32
			window              string
		}
		var ls []limit
		for rows.Next() {
			var v limit
			if e = rows.Scan(&v.scope, &v.commodity, &v.window, &v.quantity); e != nil {
				rows.Close()
				return e
			}
			ls = append(ls, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range ls {
			rule, ok := rules[v.commodity]
			if !ok || !rule.Supported || v.quantity == 0 || rule.AccountWide != (v.scope == 0) {
				continue
			}
			valid := rule.Period == 0 && v.window == "once"
			if rule.Period == 1 || rule.Period == 101 {
				prefix := "daily:"
				if rule.Period == 101 {
					prefix = "weekly:"
				}
				if strings.HasPrefix(v.window, prefix) {
					_, e := time.Parse("2006-01-02", strings.TrimPrefix(v.window, prefix))
					valid = e == nil
				}
			}
			if rule.Period == 102 && strings.HasPrefix(v.window, "monthly:") {
				_, e := time.Parse("2006-01", strings.TrimPrefix(v.window, "monthly:"))
				valid = e == nil
			}
			if !valid {
				continue
			}
			if v.scope != 0 {
				var n int
				if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE c.id=? AND c.account=? AND l.account_id=?", v.scope, account, old).Scan(&n); e != nil {
					return e
				}
				if n != 1 {
					continue
				}
			}
			if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO cash_native_limit VALUES(?,?,?,?,?)", account, v.scope, v.commodity, v.window, v.quantity); e != nil {
				return e
			}
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO cash_native_limit_import VALUES(?)", account); e != nil {
		return e
	}
	return tx.Commit()
}
func (q NativeCashQuota) reserve(ctx context.Context, tx *sql.Tx, role int64) error {
	if q.Commodity == 0 || q.Maximum == 0 || q.Packs == 0 || q.Packs > q.Maximum || q.Window == "" {
		return fmt.Errorf("cash shop purchase limit")
	}
	var a string
	if e := tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&a); e != nil {
		return e
	}
	scope := role
	if q.AccountWide {
		scope = 0
	}
	res, e := tx.ExecContext(ctx, "INSERT INTO cash_native_limit VALUES(?,?,?,?,?) ON CONFLICT(account,scope_character,commodity,window_key) DO UPDATE SET quantity=quantity+excluded.quantity WHERE quantity+excluded.quantity<=?", a, scope, q.Commodity, q.Window, q.Packs, q.Maximum)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("cash shop purchase limit reached")
	}
	return nil
}
