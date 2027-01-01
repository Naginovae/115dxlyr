package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

const aiSelectionSchema567 = `CREATE TABLE IF NOT EXISTS ai_companion_selection_567(account TEXT PRIMARY KEY,ids TEXT NOT NULL)`

// Selection is account-owned; IDs, not mutable roster slots, are persisted.
// The actor currently controlled is omitted. Historical battle receipts are not selections.
func (s *Store) AICompanionSelection567(ctx context.Context, owner int64, requested []int32) ([]Role, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var account string
	if e = tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account='local-stage1'", owner).Scan(&account); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, aiSelectionSchema567); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, rosterSelect+" ORDER BY c.slot")
	if e != nil {
		return nil, e
	}
	bySlot := map[int32]Role{}
	byID := map[int64]Role{}
	for rows.Next() {
		r, e := scanRosterRole(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		bySlot[int32(r.Slot)] = r
		byID[r.ID] = r
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	var ids []int64
	if requested != nil {
		seen := map[int64]bool{}
		for _, slot := range requested {
			if slot == -1 {
				continue
			}
			r, ok := bySlot[slot]
			if !ok || r.ID == owner || r.ID <= 0 || r.ID >= 65535 {
				return nil, fmt.Errorf("invalid companion selection")
			}
			if !seen[r.ID] && len(ids) < 3 {
				seen[r.ID] = true
				ids = append(ids, r.ID)
			}
		}
		raw, e := json.Marshal(ids)
		if e != nil {
			return nil, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO ai_companion_selection_567(account,ids) VALUES(?,?) ON CONFLICT(account) DO UPDATE SET ids=excluded.ids", account, string(raw)); e != nil {
			return nil, e
		}
	} else {
		var raw string
		e = tx.QueryRowContext(ctx, "SELECT ids FROM ai_companion_selection_567 WHERE account=?", account).Scan(&raw)
		if e == nil {
			if e = json.Unmarshal([]byte(raw), &ids); e != nil || len(ids) > 3 {
				return nil, fmt.Errorf("invalid persisted companion selection")
			}
		} else if e != sql.ErrNoRows {
			return nil, e
		} else {
			// Import only explicit historical selection rows from a uniquely mapped owner.
			var has bool
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_account_elite_companion_member') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character')").Scan(&has); e != nil {
				return nil, e
			}
			if has {
				var oldID, count int64
				if e = tx.QueryRowContext(ctx, `SELECT coalesce(min(l.account_id),0),count(DISTINCT l.account_id) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE c.account=?`, account).Scan(&oldID, &count); e != nil {
					return nil, e
				}
				if count == 1 {
					var owners int
					if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT c.account) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE l.account_id=?`, oldID).Scan(&owners); e != nil {
						return nil, e
					}
					if owners == 1 {
						rows, e := tx.QueryContext(ctx, "SELECT character_id FROM legacy_account_elite_companion_member WHERE account_id=? AND mode=2 ORDER BY position", oldID)
						if e != nil {
							return nil, e
						}
						for rows.Next() {
							var id int64
							if e = rows.Scan(&id); e != nil {
								rows.Close()
								return nil, e
							}
							ids = append(ids, id)
						}
						e = rows.Err()
						rows.Close()
						if e != nil || len(ids) > 3 {
							return nil, fmt.Errorf("invalid legacy companion selection")
						}
					}
				}
			}
		}
	}
	out := []Role{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			return nil, fmt.Errorf("duplicate companion")
		}
		seen[id] = true
		if r, ok := byID[id]; ok && id != owner && id > 0 && id < 65535 {
			out = append(out, r)
		}
	}
	return out, tx.Commit()
}

// Companion reading never seeds a new role or changes learned skills.
func (s *Store) AICompanionInitial567(ctx context.Context, r Role, source string) (InitialState, error) {
	var v InitialState
	var raw []byte
	var src string
	e := s.db.QueryRowContext(ctx, "SELECT s.state_json,s.source_sha256 FROM character_initial_state s JOIN characters c ON c.id=s.character_id WHERE c.id=? AND c.account='local-stage1'", r.ID).Scan(&raw, &src)
	if e != nil {
		return v, e
	}
	e = json.Unmarshal(raw, &v)
	if e != nil || src != source || v.Source != source || v.Profession != r.Profession || v.BirthStage != "complete" || v.PresetApplied && v.Preset != r.Growth {
		return v, fmt.Errorf("companion has no compatible completed source state")
	}
	return v, nil
}
