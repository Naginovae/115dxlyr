package characters

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// LegacyNativeComboCN retrieves the retained original C# shared preset.
// Both old pages must agree; changed/replaced roles are not eligible.
func (s *Store) LegacyNativeComboCN(ctx context.Context, r Role) ([]byte, error) {
	var present bool
	if err := s.db.QueryRowContext(ctx, `SELECT count(*)=2 FROM sqlite_master WHERE type='table' AND name IN ('legacy_character','legacy_character_skill_state')`).Scan(&present); err != nil || !present {
		return nil, err
	}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT sc.state FROM legacy_character_skill_state sc JOIN legacy_character l ON l.character_id=sc.character_id JOIN characters c on c.id=l.character_id AND c.profession=l.job AND c.slot=l.slot AND c.name=l.name WHERE c.id=? AND c.profession=? AND c.account='local-stage1'`, r.ID, r.Profession).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pages []struct{ Preset []byte }
	if err = json.Unmarshal([]byte(raw), &pages); err != nil {
		return nil, err
	}
	if len(pages) != 2 {
		return nil, fmt.Errorf("legacy skill page mismatch")
	}
	if len(pages[0].Preset) == 0 && len(pages[1].Preset) == 0 {
		return nil, nil
	}
	if !bytes.Equal(pages[0].Preset, pages[1].Preset) || len(pages[0].Preset) != 14 {
		return nil, fmt.Errorf("conflicting native presets")
	}
	return pages[0].Preset, nil
}

// Only import an original missing shared row. The caller already verified
// the original skill preset against the current profession and learned pages.
func (s *Store) ImportLegacyNativeComboCN(ctx context.Context, r Role, source string, body []byte) (bool, error) {
	original, err := s.LegacyNativeComboCN(ctx, r)
	if err != nil {
		return false, err
	}
	if len(body) != 14 || !bytes.Equal(body, original) || source == "" {
		return false, fmt.Errorf("preset not from retained original")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, comboTableCN); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS legacy_native_combo_migrated_cn(character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE) WITHOUT ROWID`); err != nil {
		return false, err
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM legacy_native_combo_migrated_cn WHERE character_id=?)`, r.ID).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		return false, tx.Commit()
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO character_combos_cn(character_id,page,source,body)
  SELECT c.id,2,?,? FROM characters c JOIN legacy_character l ON c.id=l.character_id AND c.profession=l.job AND c.slot=l.slot AND c.name=l.name WHERE c.id=? AND c.profession=? AND c.account='local-stage1'
  ON CONFLICT DO NOTHING`, source, body, r.ID, r.Profession)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO legacy_native_combo_migrated_cn(character_id) VALUES(?)`, r.ID); err != nil {
		return false, err
	}
	return n > 0, tx.Commit()
}
