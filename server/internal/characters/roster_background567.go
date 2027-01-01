package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

type RosterBackgroundOwned567 struct {
	Image   catalog.RosterBackground567
	Expires uint32
}
type RosterBackgroundState567 struct {
	Pages [5]catalog.RosterBackground567
	Owned []RosterBackgroundOwned567
}
type RosterBackgroundSelection567 struct {
	Page  uint16
	Image catalog.RosterBackground567
}

const rosterBackgroundSchema567 = `CREATE TABLE IF NOT EXISTS roster_background_seed_567(account TEXT PRIMARY KEY,source TEXT NOT NULL);CREATE TABLE IF NOT EXISTS roster_background_owned_567(account TEXT NOT NULL,category INTEGER NOT NULL,id INTEGER NOT NULL,expires INTEGER NOT NULL,PRIMARY KEY(account,category,id));CREATE TABLE IF NOT EXISTS roster_background_page_567(account TEXT NOT NULL,page INTEGER NOT NULL,category INTEGER NOT NULL,id INTEGER NOT NULL,PRIMARY KEY(account,page));`

// Account state is independent of which character (if any) is selected.
// Existing legacy records remain immutable; only the uniquely mapped owner is imported.
func (s *Store) rosterBackgroundSeed567(ctx context.Context, tx *sql.Tx, account string, r catalog.RosterBackgroundRules567) error {
	if account != "local-stage1" || r.Source == "" || !r.Images[catalog.RosterBackground567{}] {
		return fmt.Errorf("invalid account background source")
	}
	if _, e := tx.ExecContext(ctx, rosterBackgroundSchema567); e != nil {
		return e
	}
	var src string
	e := tx.QueryRowContext(ctx, "SELECT source FROM roster_background_seed_567 WHERE account=?", account).Scan(&src)
	if e == nil {
		if src != r.Source {
			return fmt.Errorf("background source mismatch")
		}
		return nil
	}
	if e != sql.ErrNoRows {
		return e
	}
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_account_roster_background') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_account_roster_background_unlock')").Scan(&has); e != nil {
		return e
	}
	if has {
		var oldID, count int64
		if e = tx.QueryRowContext(ctx, `SELECT coalesce(min(l.account_id),0),count(DISTINCT l.account_id) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE c.account=?`, account).Scan(&oldID, &count); e != nil {
			return e
		}
		if count == 1 {
			var owners int
			if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT c.account) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE l.account_id=?`, oldID).Scan(&owners); e != nil || owners != 1 {
				return fmt.Errorf("ambiguous legacy background owner")
			}
			type row struct {
				category byte
				id       uint16
				other    uint32
			}
			for _, table := range []string{"legacy_account_roster_background_unlock", "legacy_account_roster_background"} {
				owned := table == "legacy_account_roster_background_unlock"
				col := "page"
				if owned {
					col = "expires_at"
				}
				rows, e := tx.QueryContext(ctx, "SELECT category,background_id,"+col+" FROM "+table+" WHERE account_id=?", oldID)
				if e != nil {
					return e
				}
				var data []row
				for rows.Next() {
					var v row
					if e = rows.Scan(&v.category, &v.id, &v.other); e != nil {
						rows.Close()
						return e
					}
					data = append(data, v)
				}
				e = rows.Err()
				rows.Close()
				if e != nil {
					return e
				}
				for _, v := range data {
					if !r.Images[catalog.RosterBackground567{Category: v.category, ID: v.id}] {
						continue
					}
					if owned {
						if v.category != 1 || v.other > 2147483647 {
							return fmt.Errorf("invalid legacy unlock")
						}
						_, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO roster_background_owned_567(account,category,id,expires) VALUES(?,?,?,?)", account, v.category, v.id, v.other)
					} else {
						if v.other >= 5 {
							return fmt.Errorf("invalid legacy page")
						}
						_, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO roster_background_page_567(account,page,category,id) VALUES(?,?,?,?)", account, v.other, v.category, v.id)
					}
					if e != nil {
						return e
					}
				}
			}
		} else if count > 1 {
			return fmt.Errorf("ambiguous migrated accounts")
		}
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO roster_background_seed_567(account,source) VALUES(?,?)", account, r.Source)
	return e
}
func (s *Store) RosterBackground567(ctx context.Context, account string, r catalog.RosterBackgroundRules567, req *RosterBackgroundSelection567, now time.Time) (RosterBackgroundState567, error) {
	var out RosterBackgroundState567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = s.rosterBackgroundSeed567(ctx, tx, account, r); e != nil {
		return out, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT category,id,expires FROM roster_background_owned_567 WHERE account=? ORDER BY category,id", account)
	if e != nil {
		return out, e
	}
	owned := map[catalog.RosterBackground567]bool{}
	for rows.Next() {
		var v RosterBackgroundOwned567
		if e = rows.Scan(&v.Image.Category, &v.Image.ID, &v.Expires); e != nil {
			rows.Close()
			return out, e
		}
		if v.Image.Category == 1 && r.Images[v.Image] && (v.Expires == 0 || int64(v.Expires) > now.Unix()) {
			out.Owned = append(out.Owned, v)
			owned[v.Image] = true
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	allowed := func(v catalog.RosterBackground567) bool { return r.Images[v] && (v.Category == 0 || owned[v]) }
	if req != nil {
		if req.Page >= 5 || !allowed(req.Image) {
			return out, fmt.Errorf("unowned or expired background")
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO roster_background_page_567(account,page,category,id) VALUES(?,?,?,?) ON CONFLICT(account,page) DO UPDATE SET category=excluded.category,id=excluded.id", account, req.Page, req.Image.Category, req.Image.ID)
		if e != nil {
			return out, e
		}
	}
	rows, e = tx.QueryContext(ctx, "SELECT page,category,id FROM roster_background_page_567 WHERE account=?", account)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var page uint16
		var v catalog.RosterBackground567
		if e = rows.Scan(&page, &v.Category, &v.ID); e != nil {
			rows.Close()
			return out, e
		}
		if page >= 5 {
			rows.Close()
			return out, fmt.Errorf("invalid saved page")
		}
		if allowed(v) {
			out.Pages[page] = v
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
