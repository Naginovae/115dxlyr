package characters

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// WeaponSkinState567 only includes this character's owned, eligible weapon
// skin templates. Non-weapon skins are retained in their original tables.
type WeaponSkinState567 struct {
	Owned    []uint32
	Selected uint32
}

const weaponSkinSelectionSchema567 = `CREATE TABLE IF NOT EXISTS weapon_skin_selections_567(
 character_id INTEGER PRIMARY KEY, skin_id INTEGER NOT NULL CHECK(skin_id BETWEEN 0 AND 4294967294));`

func skinTable567(ctx context.Context, tx *sql.Tx, table string) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)", table).Scan(&exists)
	return exists, err
}

func readWeaponSkins567(ctx context.Context, tx *sql.Tx, role int64, eligible func(uint32) bool) (WeaponSkinState567, error) {
	var state WeaponSkinState567
	if eligible == nil {
		return state, fmt.Errorf("weapon skin catalog unavailable")
	}
	if _, err := accountForCera(ctx, tx, role); err != nil {
		return state, err
	}
	// Migration preserved stable role IDs and the owner's per-role skin archive.
	// Do not union legacy_account_skin: a skin shared by the old account isn't
	// ownership for any other character. Read existing rows, never rewrite them.
	has, err := skinTable567(ctx, tx, "legacy_character_skin")
	if err != nil {
		return state, err
	}
	if has {
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT skin_id FROM legacy_character_skin WHERE character_id=? AND skin_id BETWEEN 1 AND 4294967294 ORDER BY skin_id`, role)
		if err != nil {
			return state, err
		}
		for rows.Next() {
			var id uint32
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return state, err
			}
			if eligible(id) {
				state.Owned = append(state.Owned, id)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return state, err
		}
	}
	has, err = skinTable567(ctx, tx, "weapon_skin_owned_567")
	if err != nil {
		return state, err
	}
	if has {
		rows, err := tx.QueryContext(ctx, "SELECT skin_id FROM weapon_skin_owned_567 WHERE character_id=?", role)
		if err != nil {
			return state, err
		}
		for rows.Next() {
			var id uint32
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return state, err
			}
			if eligible(id) {
				state.Owned = append(state.Owned, id)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return state, err
		}
		slices.Sort(state.Owned)
		state.Owned = slices.Compact(state.Owned)
	}
	has, err = skinTable567(ctx, tx, "weapon_skin_selections_567")
	if err != nil {
		return state, err
	}
	saved := false
	if has {
		err = tx.QueryRowContext(ctx, `SELECT skin_id FROM weapon_skin_selections_567 WHERE character_id=?`, role).Scan(&state.Selected)
		if err != nil && err != sql.ErrNoRows {
			return state, err
		}
		saved = err == nil
	}
	if !saved {
		has, err = skinTable567(ctx, tx, "legacy_character_skin_weapon_selection")
		if err != nil {
			return state, err
		}
		if has {
			// Legacy table lacks its original primary-key constraint after archive
			// migration. Conflicting selections fail closed, rather than guessing.
			var n int
			err = tx.QueryRowContext(ctx, `SELECT count(DISTINCT skin_id),coalesce(max(skin_id),0) FROM legacy_character_skin_weapon_selection WHERE character_id=? AND skin_id BETWEEN 0 AND 4294967294`, role).Scan(&n, &state.Selected)
			if err != nil {
				return state, err
			}
			if n != 1 {
				state.Selected = 0
			}
		}
	}
	if !slices.Contains(state.Owned, state.Selected) {
		state.Selected = 0
	}
	return state, nil
}

// WeaponSkins567 has no write side effects on login. Its callback resolves
// templates from the current PVF and current role's profession/learned skills.
func (s *Store) WeaponSkins567(ctx context.Context, role int64, eligible func(uint32) bool) (WeaponSkinState567, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return WeaponSkinState567{}, err
	}
	defer tx.Rollback()
	return readWeaponSkins567(ctx, tx, role, eligible)
}

// SelectWeaponSkin567 owns the selection transaction. Selecting zero persists
// an explicit removal so the old migration selection cannot reappear.
func (s *Store) SelectWeaponSkin567(ctx context.Context, role int64, id uint32, eligible func(uint32) bool) (WeaponSkinState567, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return WeaponSkinState567{}, err
	}
	defer tx.Rollback()
	state, err := readWeaponSkins567(ctx, tx, role, eligible)
	if err != nil {
		return state, err
	}
	if id != 0 && !slices.Contains(state.Owned, id) {
		return state, fmt.Errorf("weapon skin is not owned or incompatible with the current role")
	}
	if _, err = tx.ExecContext(ctx, weaponSkinSelectionSchema567); err != nil {
		return state, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO weapon_skin_selections_567(character_id,skin_id) VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET skin_id=excluded.skin_id`, role, id); err != nil {
		return state, err
	}
	if err = tx.Commit(); err != nil {
		return state, err
	}
	state.Selected = id
	return state, nil
}
