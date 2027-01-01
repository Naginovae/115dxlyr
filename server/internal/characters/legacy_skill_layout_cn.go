package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
)

// All old skill slot positions are merely candidate placements. No rank,
// learned state, ownership, or new slot can be inferred from this archive.
func (s *Store) LegacySkillLayoutCN(ctx context.Context, r Role) (SkillLayout, error) {
	var result SkillLayout
	var present bool
	if err := s.db.QueryRowContext(ctx, `SELECT count(*)=2 FROM sqlite_master WHERE type='table' AND name IN ('legacy_character','legacy_character_skill_state')`).Scan(&present); err != nil || !present {
		return result, err
	}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT sc.state FROM legacy_character_skill_state sc JOIN legacy_character l ON l.character_id=sc.character_id JOIN characters c on c.id=l.character_id AND c.profession=l.job AND c.slot=l.slot AND c.name=l.name WHERE c.id=? AND c.profession=? AND c.account='local-stage1'`, r.ID, r.Profession).Scan(&raw)
	if err == sql.ErrNoRows {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	var pages []struct{ Skills []struct{ ID, Slot uint16 } }
	if err = json.Unmarshal([]byte(raw), &pages); err != nil {
		return result, err
	}
	if len(pages) != 2 {
		return result, fmt.Errorf("legacy skill page count mismatch")
	}
	for i, page := range pages {
		result[i] = map[uint16]uint16{}
		seen := map[uint16]bool{}
		for _, sk := range page.Skills {
			if _, ok := result[i][sk.ID]; ok || sk.ID == 0 || sk.Slot > 254 || seen[sk.Slot] {
				return SkillLayout{}, fmt.Errorf("invalid legacy skill placement")
			}
			result[i][sk.ID] = sk.Slot
			seen[sk.Slot] = true
		}
	}
	return result, nil
}

// Only insert missing placements with free slots after a current-learning
// validation performed by the caller. Preserve every explicit V7 placement
// and never restore any old position twice, even after later user edits.
func (s *Store) ImportLegacySkillLayoutCN(ctx context.Context, r Role, source string, expected, additions SkillLayout) (int, error) {
	old, err := s.LegacySkillLayoutCN(ctx, r)
	if err != nil {
		return 0, err
	}
	if old[0] == nil || old[1] == nil || source == "" {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS legacy_skill_layout_migrated_cn(character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE) WITHOUT ROWID`); err != nil {
		return 0, err
	}
	var done bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM legacy_skill_layout_migrated_cn WHERE character_id=?)`, r.ID).Scan(&done); err != nil {
		return 0, err
	}
	if done {
		return 0, tx.Commit()
	}
	var raw string
	if err = tx.QueryRowContext(ctx, `SELECT layout FROM skill_layout s JOIN characters c ON c.id=s.character_id WHERE c.id=? AND c.profession=? AND c.account='local-stage1' AND s.source=?`, r.ID, r.Profession, source).Scan(&raw); err != nil {
		return 0, err
	}
	var current SkillLayout
	if err = json.Unmarshal([]byte(raw), &current); err != nil {
		return 0, err
	}
	if !reflect.DeepEqual(current, expected) {
		return 0, fmt.Errorf("current skill layout changed during migration")
	}
	n := 0
	for i, tree := range additions {
		slots := map[uint16]bool{}
		for _, slot := range current[i] {
			slots[slot] = true
		}
		for id, slot := range tree {
			if current[i] == nil {
				current[i] = map[uint16]uint16{}
			}
			if _, ok := current[i][id]; ok || slots[slot] || id == 0 || slot > 254 {
				return 0, fmt.Errorf("migration would overwrite a current placement")
			}
			if wanted, ok := old[i][id]; !ok || wanted != slot {
				return 0, fmt.Errorf("skill placement not in the retained old data")
			}
			current[i][id] = slot
			slots[slot] = true
			n++
		}
	}
	if n > 0 {
		if err = saveSkillLayout(ctx, tx, r.ID, source, current); err != nil {
			return 0, err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO legacy_skill_layout_migrated_cn(character_id) VALUES(?)`, r.ID); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
