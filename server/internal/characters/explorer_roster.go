package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"sort"
	"time"
)

const explorerRosterSchema = `CREATE TABLE IF NOT EXISTS explorer_native_roster(account TEXT NOT NULL,job INTEGER NOT NULL,growth INTEGER NOT NULL,character_id INTEGER NOT NULL,PRIMARY KEY(account,job,growth),UNIQUE(account,character_id));
CREATE TABLE IF NOT EXISTS explorer_native_roster_init(account TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS explorer_native_roster_ops(account TEXT NOT NULL,operation TEXT NOT NULL,actor INTEGER NOT NULL,target INTEGER NOT NULL,job INTEGER NOT NULL,growth INTEGER NOT NULL,PRIMARY KEY(account,operation));`

type ExplorerClass struct{ Job, Growth, Awakening byte }
type ExplorerRoster struct {
	Registered, Candidates []Role
	Attained               []ExplorerClass
}

func explorerRoles(ctx context.Context, tx *sql.Tx, account string) ([]Role, error) {
	rows, e := tx.QueryContext(ctx, `SELECT c.id,c.slot,c.name,c.profession,c.options,c.level,c.created_at,c.fatigue,c.fatigue_used,c.bonus_fatigue,coalesce(o.stand_slot,0),c.awakening FROM characters c LEFT JOIN character_roster_layout_v38 o ON o.character_id=c.id WHERE c.account=? ORDER BY c.id`, account)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var roles []Role
	for rows.Next() {
		v, e := scanRosterRole(rows)
		if e != nil {
			return nil, e
		}
		roles = append(roles, v)
	}
	return roles, rows.Err()
}

// Restore only genuine registrations, not every owned character. The original
// roster classified attained stages independently from manually registered roles.
func (s *Store) RestoreExplorerRoster(ctx context.Context, actor int64) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, explorerRosterSchema); e != nil {
		return e
	}
	var initialized bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM explorer_native_roster_init WHERE account=?)", a).Scan(&initialized); e != nil {
		return e
	}
	if initialized {
		return tx.Commit()
	}
	old, e := legacyAccountOwner(ctx, tx, a)
	if e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_explorer_character')").Scan(&exists); e != nil {
		return e
	}
	if old != 0 && exists {
		roles, e := explorerRoles(ctx, tx, a)
		if e != nil {
			return e
		}
		byID := map[int64]Role{}
		for _, v := range roles {
			byID[v.ID] = v
		}
		rows, e := tx.QueryContext(ctx, "SELECT job,growth,character_id FROM legacy_account_explorer_character WHERE account_id=?", old)
		if e != nil {
			return e
		}
		type reg struct {
			job, growth byte
			id          int64
		}
		var entries []reg
		for rows.Next() {
			var v reg
			if e = rows.Scan(&v.job, &v.growth, &v.id); e != nil {
				rows.Close()
				return e
			}
			if r, ok := byID[v.id]; ok && r.Profession == v.job && r.Growth == v.growth && r.Awakening >= 2 {
				entries = append(entries, v)
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range entries {
			if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_roster VALUES(?,?,?,?)", a, v.job, v.growth, v.id); e != nil {
				return e
			}
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_roster_init VALUES(?)", a); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) ExplorerRoster(ctx context.Context, actor int64, filter *ExplorerClass) (ExplorerRoster, error) {
	var out ExplorerRoster
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return out, e
	}
	roles, e := explorerRoles(ctx, tx, a)
	if e != nil {
		return out, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT job,growth,character_id FROM explorer_native_roster WHERE account=?", a)
	if e != nil {
		return out, e
	}
	regs := map[[2]byte]int64{}
	for rows.Next() {
		var j, g byte
		var id int64
		if e = rows.Scan(&j, &g, &id); e != nil {
			rows.Close()
			return out, e
		}
		regs[[2]byte{j, g}] = id
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	attained := map[[2]byte]byte{}
	for _, v := range roles {
		k := [2]byte{v.Profession, v.Growth}
		if v.Growth > 0 {
			if old, ok := attained[k]; !ok || old < v.Awakening {
				attained[k] = v.Awakening
			}
		}
		if regs[k] == v.ID && v.Awakening >= 2 {
			out.Registered = append(out.Registered, v)
		}
		if filter != nil && v.Profession == filter.Job && v.Growth == filter.Growth && v.Awakening >= filter.Awakening {
			out.Candidates = append(out.Candidates, v)
		}
	}
	for k, v := range attained {
		out.Attained = append(out.Attained, ExplorerClass{k[0], k[1], v})
	}
	sort.Slice(out.Attained, func(i, j int) bool {
		a, b := out.Attained[i], out.Attained[j]
		if a.Job == b.Job {
			return a.Growth < b.Growth
		}
		return a.Job < b.Job
	})
	return out, tx.Commit()
}

// A known response layout is required before enabling mutation from wire.
// target=0 removes one registration. The operation key prevents stale replay.
func (s *Store) SetExplorerRoster(ctx context.Context, actor, target int64, k ExplorerClass, key string, transportReady bool) error {
	if !transportReady || actor <= 0 || target < 0 || k.Awakening != 2 || k.Growth == 0 || key == "" || len(key) > 160 {
		return fmt.Errorf("explorer roster transport or identity unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return e
	}
	var oldActor, oldTarget int64
	var j, g byte
	e = tx.QueryRowContext(ctx, "SELECT actor,target,job,growth FROM explorer_native_roster_ops WHERE account=? AND operation=?", a, key).Scan(&oldActor, &oldTarget, &j, &g)
	if e == nil {
		if oldActor != actor || oldTarget != target || j != k.Job || g != k.Growth {
			return fmt.Errorf("explorer roster replay conflict")
		}
		return tx.Commit()
	}
	if e != sql.ErrNoRows {
		return e
	}
	if target == 0 {
		_, e = tx.ExecContext(ctx, "DELETE FROM explorer_native_roster WHERE account=? AND job=? AND growth=?", a, k.Job, k.Growth)
	} else {
		roles, err := explorerRoles(ctx, tx, a)
		if err != nil {
			return err
		}
		valid := false
		for _, v := range roles {
			if v.ID == target && v.Profession == k.Job && v.Growth == k.Growth && v.Awakening >= 2 {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("explorer roster candidate invalid")
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM explorer_native_roster WHERE account=? AND character_id=? AND (job<>? OR growth<>?)", a, target, k.Job, k.Growth); e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_roster VALUES(?,?,?,?) ON CONFLICT(account,job,growth) DO UPDATE SET character_id=excluded.character_id", a, k.Job, k.Growth, target)
	}
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_native_roster_ops VALUES(?,?,?,?,?,?)", a, key, actor, target, k.Job, k.Growth); e != nil {
		return e
	}
	return tx.Commit()
}

// On a real role selection, synchronize account-level gains against saved
// high water checkpoints; the backend never requires a guessed 567 UI packet.
func (s *Store) RefreshExplorerWallet(ctx context.Context, actor int64, rules *catalog.ExplorerWalletCatalog, now time.Time) error {
	if rules == nil {
		return fmt.Errorf("explorer source absent")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return e
	}
	if e = syncExplorerWallet(ctx, tx, a, rules, now); e != nil {
		return e
	}
	return tx.Commit()
}
