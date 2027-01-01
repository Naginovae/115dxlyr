package characters

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"strings"
)

// Character group 5 owns native dungeon/one-time guide settings. Groups 18–20
// are the additional character option blocks restored by the reference C# N2821.
const characterSettingsCNSchema = `CREATE TABLE IF NOT EXISTS character_settings_cn(
    character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    option_group INTEGER NOT NULL CHECK(option_group IN (5,18,19,20)),
    setting_id INTEGER NOT NULL CHECK(setting_id >= 0 AND ((option_group=5 AND setting_id<176) OR (option_group=18 AND setting_id<6) OR (option_group IN (19,20) AND setting_id<128))),
    setting_value INTEGER NOT NULL CHECK(setting_value BETWEEN 0 AND 65535),
    PRIMARY KEY(character_id,option_group,setting_id))`

func characterSettingCapacityCN(group byte) uint16 {
	switch group {
	case 5:
		return 176
	case 18:
		return 6
	case 19, 20:
		return 128
	default:
		return 0
	}
}

// 56.7.15 enlarged the native dungeon-guide group from 175 to 176
// entries. Upgrade only our own stage42/43 table; preserve all prior deltas.
// SQLite keeps the original CHECK expression after CREATE IF NOT EXISTS.
func ensureCharacterSettingsCNSchema(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, characterSettingsCNSchema); err != nil {
		return err
	}
	var schema string
	if err := tx.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type='table' AND name='character_settings_cn'`).Scan(&schema); err != nil {
		return err
	}
	if !strings.Contains(schema, "setting_id<175") {
		return nil
	}
	for _, statement := range []string{
		`ALTER TABLE character_settings_cn RENAME TO character_settings_cn_v175_backup`,
		characterSettingsCNSchema,
		`INSERT INTO character_settings_cn(character_id,option_group,setting_id,setting_value) SELECT character_id,option_group,setting_id,setting_value FROM character_settings_cn_v175_backup`,
		`DROP TABLE character_settings_cn_v175_backup`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func characterSettingOwnerCN(ctx context.Context, tx *sql.Tx, role int64) error {
	var found int
	if role <= 0 {
		return fmt.Errorf("invalid character settings owner")
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM characters WHERE id=?`, role).Scan(&found); err != nil {
		return err
	}
	if found != 1 {
		return fmt.Errorf("character settings owner absent")
	}
	return nil
}

// CharacterSettingsCN restores inherited settings only for the selected role,
// then overlays its live changes. A migrated or later saved zero is explicit.
// No missing guide is ever synthesized as completed.
func (s *Store) CharacterSettingsCN(ctx context.Context, role int64) (map[byte]map[uint16]uint16, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = characterSettingOwnerCN(ctx, tx, role); err != nil {
		return nil, err
	}
	if err = ensureCharacterSettingsCNSchema(ctx, tx); err != nil {
		return nil, err
	}
	out := make(map[byte]map[uint16]uint16, 4)
	for _, g := range []byte{5, 18, 19, 20} {
		out[g] = map[uint16]uint16{}
	}
	load := func(query string, overlay bool) error {
		rows, e := tx.QueryContext(ctx, query, role)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var g, k, v int
			if e = rows.Scan(&g, &k, &v); e != nil {
				return e
			}
			cap := characterSettingCapacityCN(byte(g))
			if g < 0 || g > 255 || cap == 0 || k < 0 || k >= int(cap) || v < 0 || v > 65535 {
				return fmt.Errorf("invalid character settings row %d/%d", g, k)
			}
			if prev, exists := out[byte(g)][uint16(k)]; exists && !overlay && prev != uint16(v) {
				return fmt.Errorf("conflicting inherited character setting %d/%d", g, k)
			}
			out[byte(g)][uint16(k)] = uint16(v)
		}
		return rows.Err()
	}
	for _, legacy := range []struct{ name, query string }{
		{"legacy_character_dungeon_setting", `SELECT 5,setting_key,setting_value FROM legacy_character_dungeon_setting WHERE character_id=?`},
		{"legacy_character_client_option", `SELECT option_group,option_key,option_value FROM legacy_character_client_option WHERE character_id=? AND option_group IN (18,19,20)`},
	} {
		var exists int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, legacy.name).Scan(&exists); err != nil {
			return nil, err
		}
		if exists != 0 {
			if err = load(legacy.query, false); err != nil {
				return nil, err
			}
		}
	}
	// Earlier Go builds accepted these same character-only C2377 lock lists
	// in a separate keyboard table. Use that real saved data as a fallback
	// over inherited settings; the current C2377 overlay below always wins,
	// including an explicit 0xffff list terminator (unlock).
	var oldLocks int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='skill_locks_cn'`).Scan(&oldLocks); err != nil {
		return nil, err
	}
	if oldLocks != 0 {
		for _, group := range []byte{19, 20} {
			old, _, e := readHotkeysCN(ctx, tx, role, group)
			if e != nil {
				return nil, e
			}
			for key, value := range old.Character {
				out[group][key] = binary.LittleEndian.Uint16(value)
			}
		}
	}
	if err = load(`SELECT option_group,setting_id,setting_value FROM character_settings_cn WHERE character_id=?`, true); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveCharacterSettingsCN merges verified local deltas atomically; other
// character groups and inherited records remain untouched.
func (s *Store) SaveCharacterSettingsCN(ctx context.Context, role int64, group byte, values map[uint16]uint16) error {
	cap := characterSettingCapacityCN(group)
	if cap == 0 || len(values) == 0 || len(values) > int(cap) {
		return fmt.Errorf("invalid character settings group/count %d/%d", group, len(values))
	}
	for key := range values {
		if key >= cap {
			return fmt.Errorf("invalid character setting key %d in group %d", key, group)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = characterSettingOwnerCN(ctx, tx, role); err != nil {
		return err
	}
	if err = ensureCharacterSettingsCNSchema(ctx, tx); err != nil {
		return err
	}
	up, err := tx.PrepareContext(ctx, `INSERT INTO character_settings_cn(character_id,option_group,setting_id,setting_value) VALUES(?,?,?,?) ON CONFLICT(character_id,option_group,setting_id) DO UPDATE SET setting_value=excluded.setting_value`)
	if err != nil {
		return err
	}
	defer up.Close()
	for k, v := range values {
		if _, err = up.ExecContext(ctx, role, group, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}
