package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"strings"
	"time"
)

// The native cash purchase receipt preserves the server-authenticated daily
// quota window even after the item moved to a different bag slot. Do not
// invent acquisition times from the item name or reset an unknown lifetime.
func dailyCashFatiguePurchase567(ctx context.Context, tx *sql.Tx, role int64, account, today string) (current, expired bool, err error) {
	var exists bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='cash_native_purchase_receipt')").Scan(&exists); err != nil || !exists {
		return
	}
	rows, e := tx.QueryContext(ctx, `SELECT payload,result FROM cash_native_purchase_receipt WHERE account=? AND role=?`, account, role)
	if e != nil {
		return false, false, e
	}
	defer rows.Close()
	latest := ""
	for rows.Next() {
		var payload, result []byte
		if e = rows.Scan(&payload, &result); e != nil {
			return false, false, e
		}
		var req struct {
			Count uint32
			Def   struct {
				Template    uint32
				NativeQuota *NativeCashQuota
			}
		}
		var item Item
		if json.Unmarshal(payload, &req) != nil || json.Unmarshal(result, &item) != nil || req.Count != 1 || req.Def.Template != catalog.DailyCashFatigue50 || item.Template != catalog.DailyCashFatigue50 || item.Quantity != 1 || req.Def.NativeQuota == nil {
			continue
		}
		q := req.Def.NativeQuota
		if q.Commodity != 105952 || q.Maximum != 1 || q.Packs != 1 || q.AccountWide || !strings.HasPrefix(q.Window, "daily:") {
			continue
		}
		day := strings.TrimPrefix(q.Window, "daily:")
		if _, e = time.Parse("2006-01-02", day); e != nil {
			continue
		}
		if day > latest {
			latest = day
		}
	}
	if e = rows.Err(); e != nil {
		return false, false, e
	}
	if latest > today {
		return false, false, nil // never delete or authorize a future-dated receipt
	}
	return latest == today, latest != "" && latest < today, nil
}

// The source daily item is not permanent. Remove only a single exact bag
// stack whose authenticated purchase belongs to an expired game day. If
// origin is missing/ambiguous, fail closed on use without deleting it.
func expireDailyCashFatigue567(ctx context.Context, tx *sql.Tx, today string) error {
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='stackable_items')").Scan(&exists); e != nil || !exists {
		return e
	}
	rows, e := tx.QueryContext(ctx, `SELECT c.id,c.account,min(s.slot),count(*),sum(s.quantity) FROM stackable_items s JOIN characters c ON c.id=s.character_id WHERE s.template=? GROUP BY c.id,c.account`, catalog.DailyCashFatigue50)
	if e != nil {
		return e
	}
	type owned struct {
		role       int64
		account    string
		slot       uint16
		count, qty uint32
	}
	var found []owned
	for rows.Next() {
		var v owned
		if e = rows.Scan(&v.role, &v.account, &v.slot, &v.count, &v.qty); e != nil {
			rows.Close()
			return e
		}
		if v.count == 1 && v.qty == 1 {
			found = append(found, v)
		}
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return e
	}
	rows.Close()
	for _, v := range found {
		_, expired, e := dailyCashFatiguePurchase567(ctx, tx, v.role, v.account, today)
		if e != nil {
			return e
		}
		if !expired {
			continue
		}
		if _, e = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=1`, v.role, v.slot, catalog.DailyCashFatigue50); e != nil {
			return e
		}
	}
	return nil
}
