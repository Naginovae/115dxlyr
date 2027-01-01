package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"math"
	"time"
)

const explorerWalletSchema = `CREATE TABLE IF NOT EXISTS explorer_native_account(account TEXT PRIMARY KEY,legacy_account INTEGER NOT NULL,name BLOB NOT NULL,earned INTEGER NOT NULL CHECK(earned>=0));
CREATE TABLE IF NOT EXISTS explorer_native_contribution(account TEXT NOT NULL,character_id INTEGER NOT NULL,experience INTEGER NOT NULL CHECK(experience>=0),PRIMARY KEY(account,character_id));
CREATE TABLE IF NOT EXISTS explorer_native_wallet(account TEXT NOT NULL,shop INTEGER NOT NULL,period TEXT NOT NULL,points INTEGER NOT NULL CHECK(points>=0),remainder INTEGER NOT NULL CHECK(remainder>=0),checkpoint INTEGER NOT NULL CHECK(checkpoint>=0),PRIMARY KEY(account,shop));
CREATE TABLE IF NOT EXISTS explorer_native_purchase(account TEXT NOT NULL,shop INTEGER NOT NULL,item INTEGER NOT NULL,period TEXT NOT NULL,quantity INTEGER NOT NULL,PRIMARY KEY(account,shop,item,period));
CREATE TABLE IF NOT EXISTS explorer_native_receipt(account TEXT NOT NULL,operation TEXT NOT NULL,character_id INTEGER NOT NULL,shop INTEGER NOT NULL,item INTEGER NOT NULL,quantity INTEGER NOT NULL,cost INTEGER NOT NULL,period TEXT NOT NULL,PRIMARY KEY(account,operation));`

type ExplorerWallet struct {
	Shop              byte
	Period            string
	Points, Remainder uint32
	Checkpoint        uint64
}
type ExplorerWalletState struct {
	Name                             []byte
	Earned, Contribution, Experience uint64
	Level                            uint32
	Wallets                          []ExplorerWallet
}

func explorerAccount(ctx context.Context, tx *sql.Tx, role int64) (string, error) {
	var a string
	e := tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&a)
	return a, e
}
func explorerPeriod(now time.Time) string {
	return now.In(time.FixedZone("CN", 8*3600)).Format("200601")
}
func (s *Store) RestoreExplorerWallet(ctx context.Context, role int64, rules *catalog.ExplorerWalletCatalog, now time.Time) error {
	if rules == nil {
		return fmt.Errorf("explorer source unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	account, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, explorerWalletSchema); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM explorer_native_account WHERE account=?)", account).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return tx.Commit()
	}
	old, e := legacyAccountOwner(ctx, tx, account)
	if e != nil {
		return e
	}
	name := []byte{}
	var earned uint64
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_explorer')").Scan(&exists); e != nil {
		return e
	}
	migrated := false
	if old != 0 && exists {
		e = tx.QueryRowContext(ctx, "SELECT name,earned_experience FROM legacy_account_explorer WHERE account_id=?", old).Scan(&name, &earned)
		if e != nil && e != sql.ErrNoRows {
			return e
		}
		migrated = e == nil
	}
	if len(name) > 16 || earned > math.MaxInt64 {
		return fmt.Errorf("invalid legacy explorer identity")
	}
	if migrated {
		// Preserve the old per-role high-water contribution and its independently
		// stored earned balance. Recomputing earned from the sum would inflate it.
		if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_contribution SELECT ?,l.character_id,l.experience FROM legacy_account_explorer_contribution l JOIN characters c ON c.id=l.character_id WHERE l.account_id=? AND c.account=?", account, old, account); e != nil {
			return e
		}
	} else {
		if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_contribution SELECT ?,c.id,coalesce(x.total,0) FROM characters c LEFT JOIN experience x ON x.character_id=c.id WHERE c.account=?", account, account); e != nil {
			return e
		}
		if e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(experience),0) FROM explorer_native_contribution WHERE account=?", account).Scan(&earned); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_account VALUES(?,?,?,?)", account, old, name, earned); e != nil {
		return e
	}
	if migrated {
		rows, e := tx.QueryContext(ctx, "SELECT shop,period,points,remainder,checkpoint FROM legacy_account_explorer_wallet WHERE account_id=?", old)
		if e != nil {
			return e
		}
		var wallets []ExplorerWallet
		for rows.Next() {
			var w ExplorerWallet
			if e = rows.Scan(&w.Shop, &w.Period, &w.Points, &w.Remainder, &w.Checkpoint); e != nil {
				rows.Close()
				return e
			}
			r, ok := rules.Shops[w.Shop]
			if !ok || len(w.Period) != 6 || w.Points > r.Maximum || w.Checkpoint > earned || r.ExperiencePerPoint != 0 && w.Remainder >= r.ExperiencePerPoint {
				rows.Close()
				return fmt.Errorf("invalid old explorer wallet")
			}
			wallets = append(wallets, w)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range wallets {
			if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_wallet VALUES(?,?,?,?,?,?)", account, v.Shop, v.Period, v.Points, v.Remainder, v.Checkpoint); e != nil {
				return e
			}
		}
		// Do not resurrect receipts as rewards; only migrate spent quota/identity.
		for _, name := range []string{"purchase", "receipt"} {
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name=?)", "legacy_account_explorer_"+name).Scan(&exists); e != nil {
				return e
			}
			if !exists {
				continue
			}
			if name == "purchase" {
				_, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_purchase SELECT ?,shop,item,period,quantity FROM legacy_account_explorer_purchase WHERE account_id=?", account, old)
			} else {
				_, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_receipt SELECT ?,operation,character_id,shop,item,quantity,cost,period FROM legacy_account_explorer_receipt WHERE account_id=?", account, old)
			}
			if e != nil {
				return e
			}
		}
	}
	// New shops start at the current earned checkpoint, never at zero (which
	// would re-award points already earned before conversion).
	for k := range rules.Shops {
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO explorer_native_wallet VALUES(?,?,?,0,0,?)", account, k, explorerPeriod(now), earned); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func explorerWalletState(ctx context.Context, tx *sql.Tx, account string, rules *catalog.ExplorerWalletCatalog) (ExplorerWalletState, error) {
	var out ExplorerWalletState
	if e := tx.QueryRowContext(ctx, "SELECT name,earned FROM explorer_native_account WHERE account=?", account).Scan(&out.Name, &out.Earned); e != nil {
		return out, e
	}
	if e := tx.QueryRowContext(ctx, "SELECT coalesce(sum(experience),0) FROM explorer_native_contribution WHERE account=?", account).Scan(&out.Contribution); e != nil {
		return out, e
	}
	level, remainder, e := rules.Project(out.Contribution)
	if e != nil {
		return out, e
	}
	out.Level, out.Experience = level, remainder
	rows, e := tx.QueryContext(ctx, "SELECT shop,period,points,remainder,checkpoint FROM explorer_native_wallet WHERE account=? ORDER BY shop", account)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var w ExplorerWallet
		if e = rows.Scan(&w.Shop, &w.Period, &w.Points, &w.Remainder, &w.Checkpoint); e != nil {
			return out, e
		}
		out.Wallets = append(out.Wallets, w)
	}
	return out, rows.Err()
}
func (s *Store) ExplorerWalletState(ctx context.Context, role int64, rules *catalog.ExplorerWalletCatalog) (ExplorerWalletState, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return ExplorerWalletState{}, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return ExplorerWalletState{}, e
	}
	v, e := explorerWalletState(ctx, tx, a, rules)
	if e != nil {
		return v, e
	}
	return v, tx.Commit()
}
func syncExplorerWallet(ctx context.Context, tx *sql.Tx, a string, rules *catalog.ExplorerWalletCatalog, now time.Time) error {
	// Real new gains only, using the original high-water policy.
	rows, e := tx.QueryContext(ctx, "SELECT c.id,coalesce(x.total,0),coalesce(p.experience,0) FROM characters c LEFT JOIN experience x ON c.id=x.character_id LEFT JOIN explorer_native_contribution p ON p.account=c.account AND p.character_id=c.id WHERE c.account=?", a)
	if e != nil {
		return e
	}
	type contribution struct {
		id            int64
		actual, prior uint64
	}
	var r []contribution
	for rows.Next() {
		var v contribution
		if e = rows.Scan(&v.id, &v.actual, &v.prior); e != nil {
			rows.Close()
			return e
		}
		r = append(r, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	var increase uint64
	for _, v := range r {
		if v.actual > v.prior {
			if v.actual-v.prior > math.MaxInt64-increase {
				return fmt.Errorf("explorer experience overflow")
			}
			increase += v.actual - v.prior
			if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_contribution VALUES(?,?,?) ON CONFLICT(account,character_id) DO UPDATE SET experience=excluded.experience", a, v.id, v.actual); e != nil {
				return e
			}
		}
	}
	if increase > 0 {
		res, e := tx.ExecContext(ctx, "UPDATE explorer_native_account SET earned=earned+? WHERE account=? AND earned<=?", increase, a, uint64(math.MaxInt64)-increase)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("explorer earned overflow")
		}
	}
	state, e := explorerWalletState(ctx, tx, a, rules)
	if e != nil {
		return e
	}
	period := explorerPeriod(now)
	for _, v := range state.Wallets {
		r, ok := rules.Shops[v.Shop]
		if !ok || v.Checkpoint > state.Earned {
			return fmt.Errorf("invalid explorer wallet state")
		}
		if v.Period != period && r.Reset {
			v.Points, v.Remainder, v.Checkpoint = 0, 0, state.Earned
		}
		if r.ExperiencePerPoint > 0 && state.Earned > v.Checkpoint {
			available := state.Earned - v.Checkpoint + uint64(v.Remainder)
			units := available / uint64(r.ExperiencePerPoint)
			if units > 0 && units > uint64(r.Maximum)/uint64(r.PointsPerStep) {
				v.Points = r.Maximum
			} else {
				gain := units * uint64(r.PointsPerStep)
				v.Points = uint32(min(uint64(r.Maximum), uint64(v.Points)+gain))
			}
			v.Remainder = uint32(available % uint64(r.ExperiencePerPoint))
		}
		if _, e = tx.ExecContext(ctx, "UPDATE explorer_native_wallet SET period=?,points=?,remainder=?,checkpoint=? WHERE account=? AND shop=?", period, v.Points, v.Remainder, state.Earned, a, v.Shop); e != nil {
			return e
		}
	}
	return nil
}

// Purchase backend exists for a validated wire adapter only. Current 565/567
// C1395 response evidence explicitly rejects the old roster shape, so no
// formal C1406 handler invokes this with transportReady=true.
func (s *Store) BuyExplorerWallet(ctx context.Context, role int64, shop byte, id, count uint32, key string, rules *catalog.ExplorerWalletCatalog, lookup func(uint32) (catalog.Item, bool), now time.Time, transportReady bool) (Item, error) {
	if !transportReady || rules == nil || lookup == nil || count == 0 || key == "" || len(key) > 160 {
		return Item{}, fmt.Errorf("explorer purchase transport or identity unavailable")
	}
	r, ok := rules.Shops[shop]
	offer, found := r.Offers[id]
	if !ok || !found || count > offer.Limit {
		return Item{}, fmt.Errorf("invalid explorer offer")
	}
	def, ok := lookup(id)
	if !ok || !def.Stackable {
		return Item{}, fmt.Errorf("explorer item not supported by native grant")
	}
	lo, hi, ok := StackableSlotRange(def.Kind)
	if !ok {
		return Item{}, fmt.Errorf("explorer item page unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Item{}, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return Item{}, e
	}
	var oldRole int64
	var oldShop byte
	var oldID, oldCount uint32
	e = tx.QueryRowContext(ctx, "SELECT character_id,shop,item,quantity FROM explorer_native_receipt WHERE account=? AND operation=?", a, key).Scan(&oldRole, &oldShop, &oldID, &oldCount)
	if e == nil {
		if oldRole != role || oldShop != shop || oldID != id || oldCount != count {
			return Item{}, fmt.Errorf("explorer purchase receipt conflict")
		}
		return Item{Template: id}, nil
	}
	if e != sql.ErrNoRows {
		return Item{}, e
	}
	if e = syncExplorerWallet(ctx, tx, a, rules, now); e != nil {
		return Item{}, e
	}
	state, e := explorerWalletState(ctx, tx, a, rules)
	if e != nil {
		return Item{}, e
	}
	if state.Level < offer.Level {
		return Item{}, fmt.Errorf("explorer level insufficient")
	}
	period := explorerPeriod(now)
	var prior uint32
	if e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(quantity),0) FROM explorer_native_purchase WHERE account=? AND item=? AND period=?", a, id, period).Scan(&prior); e != nil {
		return Item{}, e
	}
	if count > offer.Limit || prior > offer.Limit-count {
		return Item{}, fmt.Errorf("explorer monthly limit")
	}
	cost := uint64(offer.Price) * uint64(count)
	if cost > math.MaxUint32 {
		return Item{}, fmt.Errorf("explorer cost overflow")
	}
	v, e := tx.ExecContext(ctx, "UPDATE explorer_native_wallet SET points=points-? WHERE account=? AND shop=? AND points>=?", cost, a, shop, cost)
	if e != nil {
		return Item{}, e
	}
	if n, _ := v.RowsAffected(); n != 1 {
		return Item{}, fmt.Errorf("explorer balance insufficient")
	}
	used, e := usedBagSlots(ctx, tx, role)
	if e != nil {
		return Item{}, e
	}
	item, e := placeStackable(ctx, tx, role, id, count, def.StackLimit, lo, hi, used)
	if e != nil {
		return Item{}, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_purchase VALUES(?,?,?,?,?) ON CONFLICT(account,shop,item,period) DO UPDATE SET quantity=quantity+excluded.quantity", a, shop, id, period, count); e != nil {
		return Item{}, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_receipt VALUES(?,?,?,?,?,?,?,?)", a, key, role, shop, id, count, cost, period); e != nil {
		return Item{}, e
	}
	return item, tx.Commit()
}
