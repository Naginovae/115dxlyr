package characters

import (
	"context"
	"encoding/binary"
	"fmt"
)

type LegacyPreferencesReport struct {
	HotkeyGroups, DisplayKeys int
}

// Migration is one-time and only fills missing rows. No old snapshot is
// allowed to overwrite a current explicit value or re-create a deleted override.
func (s *Store) MigrateLegacyPreferencesCN(ctx context.Context, includeDisplay bool) (LegacyPreferencesReport, error) {
	var out LegacyPreferencesReport
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, hotkeysCNSchema); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, displaySettingsCNSchema); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS legacy_preferences_migration_cn(part TEXT PRIMARY KEY) WITHOUT ROWID`); err != nil {
		return out, err
	}
	exists := func(table string) (bool, error) {
		var yes bool
		e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)`, table).Scan(&yes)
		return yes, e
	}
	sourceExists, err := exists("legacy_character")
	if err != nil || !sourceExists {
		return out, err
	}
	// Prove one retained source account maps to exactly one active local account.
	// A character that has been renamed/replaced is not considered proof.
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT l.account_id,c.account FROM legacy_character l JOIN characters c
      ON c.id=l.character_id AND c.profession=l.job AND c.slot=l.slot AND c.name=l.name`)
	if err != nil {
		return out, err
	}
	var ids []int64
	var account string
	for rows.Next() {
		var id int64
		var a string
		if err = rows.Scan(&id, &a); err != nil {
			rows.Close()
			return out, err
		}
		ids = append(ids, id)
		account = a
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(ids) != 1 || account != "local-stage1" {
		return out, fmt.Errorf("legacy preferences owner is absent or ambiguous")
	}
	legacyAccount := ids[0]
	done := func(part string) (bool, error) {
		var yes bool
		e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM legacy_preferences_migration_cn WHERE part=?)`, part).Scan(&yes)
		return yes, e
	}
	mark := func(part string) error {
		_, e := tx.ExecContext(ctx, `INSERT INTO legacy_preferences_migration_cn(part) VALUES(?)`, part)
		return e
	}
	already, err := done("hotkeys-v1")
	if err != nil {
		return out, err
	}
	if !already {
		type row struct {
			owner int64
			group byte
			blob  []byte
		}
		var all []row
		for _, cfg := range []struct{ table, query string }{
			{"legacy_account_hotkey", `SELECT 0,group_id,bindings FROM legacy_account_hotkey WHERE account_id=?`},
			{"legacy_character_hotkey", `SELECT l.character_id,h.group_id,h.bindings FROM legacy_character_hotkey h JOIN legacy_character l ON l.character_id=h.character_id JOIN characters c ON c.id=l.character_id AND c.profession=l.job AND c.slot=l.slot AND c.name=l.name AND c.account='local-stage1' WHERE l.account_id=?`},
			{"legacy_account_chat_shortcut", `SELECT 0,7,entries FROM legacy_account_chat_shortcut WHERE account_id=?`},
			{"legacy_character_chat_shortcut", `SELECT l.character_id,7,h.entries FROM legacy_character_chat_shortcut h JOIN legacy_character l ON l.character_id=h.character_id JOIN characters c ON c.id=l.character_id AND c.profession=l.job AND c.slot=l.slot AND c.name=l.name AND c.account='local-stage1' WHERE l.account_id=?`},
		} {
			yes, e := exists(cfg.table)
			if e != nil {
				return out, e
			}
			if !yes {
				continue
			}
			rs, e := tx.QueryContext(ctx, cfg.query, legacyAccount)
			if e != nil {
				return out, e
			}
			for rs.Next() {
				var item row
				if e = rs.Scan(&item.owner, &item.group, &item.blob); e != nil {
					rs.Close()
					return out, e
				}
				all = append(all, item)
			}
			e = rs.Err()
			rs.Close()
			if e != nil {
				return out, e
			}
		}
		seen := map[[2]int64]bool{}
		for _, r := range all {
			key := [2]int64{r.owner, int64(r.group)}
			limit, width := HotkeyShapeCN(r.group)
			stride := width + 2
			if seen[key] || limit == 0 || len(r.blob)%stride != 0 || len(r.blob)/stride > int(limit) {
				return out, fmt.Errorf("invalid legacy hotkey group")
			}
			seen[key] = true
			actions := map[uint16]bool{}
			for i := 0; i < len(r.blob); i += stride {
				a := binary.LittleEndian.Uint16(r.blob[i:])
				if int(a) >= limit || actions[a] {
					return out, fmt.Errorf("invalid legacy hotkey action")
				}
				actions[a] = true
			}
			if r.blob == nil {
				r.blob = []byte{}
			}
			result, e := tx.ExecContext(ctx, `INSERT INTO hotkeys_cn(account,character_id,group_id,bindings) VALUES(?,?,?,coalesce(?,zeroblob(0))) ON CONFLICT DO NOTHING`, account, r.owner, r.group, r.blob)
			if e != nil {
				return out, e
			}
			n, e := result.RowsAffected()
			if e != nil {
				return out, e
			}
			out.HotkeyGroups += int(n)
		}
		if err = mark("hotkeys-v1"); err != nil {
			return out, err
		}
	}
	if includeDisplay {
		already, err = done("display-v1")
		if err != nil {
			return out, err
		}
		if !already {
			yes, e := exists("legacy_account_client_setting")
			if e != nil {
				return out, e
			}
			if yes {
				rs, e := tx.QueryContext(ctx, `SELECT setting_key,setting_value FROM legacy_account_client_setting WHERE account_id=?`, legacyAccount)
				if e != nil {
					return out, e
				}
				options := map[int]int{}
				for rs.Next() {
					var k, v int
					if e = rs.Scan(&k, &v); e != nil {
						rs.Close()
						return out, e
					}
					if old, ok := options[k]; k < 0 || k > 297 || v < 0 || v > 65535 || ok && old != v {
						rs.Close()
						return out, fmt.Errorf("invalid legacy display setting")
					}
					options[k] = v
				}
				e = rs.Err()
				rs.Close()
				if e != nil {
					return out, e
				}
				for k, v := range options {
					result, e := tx.ExecContext(ctx, `INSERT INTO account_display_settings_cn(account,setting_id,setting_value) VALUES(?,?,?) ON CONFLICT DO NOTHING`, account, k, v)
					if e != nil {
						return out, e
					}
					n, e := result.RowsAffected()
					if e != nil {
						return out, e
					}
					out.DisplayKeys += int(n)
				}
			}
			if err = mark("display-v1"); err != nil {
				return out, err
			}
		}
	}
	return out, tx.Commit()
}
