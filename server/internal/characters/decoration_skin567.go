package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"slices"
)

type DecorationSkinState567 struct {
	Character, Account []uint32
	Selected           uint32
}

func (s DecorationSkinState567) Owns(id uint32) bool {
	return slices.Contains(s.Character, id) || slices.Contains(s.Account, id)
}

const decorationSelectionSchema567 = `CREATE TABLE IF NOT EXISTS decoration_skin_selections_567(character_id INTEGER NOT NULL REFERENCES characters(id),category INTEGER NOT NULL CHECK(category IN (7,8)), skin_id INTEGER NOT NULL, PRIMARY KEY(character_id,category))`
const decorationOwnedSchema567 = `CREATE TABLE IF NOT EXISTS decoration_skin_owned_567(character_id INTEGER NOT NULL REFERENCES characters(id),skin_id INTEGER NOT NULL,PRIMARY KEY(character_id,skin_id));CREATE TABLE IF NOT EXISTS decoration_skin_account_567(account TEXT NOT NULL,skin_id INTEGER NOT NULL,PRIMARY KEY(account,skin_id));`

func readDecorationSkins567(ctx context.Context, tx *sql.Tx, role int64, category byte, cat *catalog.DecorationSkinCatalog567) (DecorationSkinState567, error) {
	var state DecorationSkinState567
	if cat == nil || category != 7 && category != 8 {
		return state, fmt.Errorf("invalid decoration category")
	}
	def := cat.Defaults[category]
	if f, ok := cat.Family(def); !ok || f != category {
		return state, fmt.Errorf("invalid decoration default")
	}
	acc, e := accountForCera(ctx, tx, role)
	if e != nil {
		return state, e
	}
	state.Character = []uint32{def}
	load := func(table, key string, owner any, into *[]uint32) error {
		has, e := skinTable567(ctx, tx, table)
		if e != nil || !has {
			return e
		}
		rows, e := tx.QueryContext(ctx, "SELECT DISTINCT skin_id FROM "+table+" WHERE "+key+"=? AND skin_id BETWEEN 1 AND 4294967294", owner)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			if e = rows.Scan(&id); e != nil {
				return e
			}
			if f, ok := cat.Family(id); ok && f == category {
				*into = append(*into, id)
			}
		}
		return rows.Err()
	}
	if e = load("legacy_character_skin", "character_id", role, &state.Character); e != nil {
		return state, e
	}
	if e = load("decoration_skin_owned_567", "character_id", role, &state.Character); e != nil {
		return state, e
	}
	legacy, e := frameLegacyAccount567(ctx, tx, acc)
	if e != nil {
		return state, e
	}
	if legacy > 0 {
		if e = load("legacy_account_skin", "account_id", legacy, &state.Account); e != nil {
			return state, e
		}
	}
	if e = load("decoration_skin_account_567", "account", acc, &state.Account); e != nil {
		return state, e
	}
	state.Account = frameSkinSort567(state.Account)
	state.Account = slices.DeleteFunc(state.Account, func(id uint32) bool { return id == def })
	state.Character = frameSkinSort567(state.Character)
	state.Character = slices.DeleteFunc(state.Character, func(id uint32) bool { return slices.Contains(state.Account, id) })
	state.Selected = def
	var id uint32
	var selected []byte
	has, e := skinTable567(ctx, tx, "decoration_skin_selections_567")
	if e != nil {
		return state, e
	}
	live := false
	if has {
		e = tx.QueryRowContext(ctx, `SELECT skin_id FROM decoration_skin_selections_567 WHERE character_id=? AND category=?`, role, category).Scan(&id)
		if e != nil && e != sql.ErrNoRows {
			return state, e
		}
		live = e == nil
	}
	if !live {
		has, e = skinTable567(ctx, tx, "legacy_character_skin_selection_ext")
		if e != nil {
			return state, e
		}
		if has {
			var n int
			if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT skin_ids) FROM legacy_character_skin_selection_ext WHERE character_id=? AND category=?`, role, category).Scan(&n); e != nil {
				return state, e
			}
			if n == 1 {
				if e = tx.QueryRowContext(ctx, `SELECT skin_ids FROM legacy_character_skin_selection_ext WHERE character_id=? AND category=? LIMIT 1`, role, category).Scan(&selected); e != nil {
					return state, e
				}
				if len(selected) == 4 {
					ids, e := frameSkinIDs567(selected)
					if e != nil {
						return state, e
					}
					id = ids[0]
				}
			}
		}
	}
	if f, ok := cat.Family(id); ok && f == category && state.Owns(id) {
		state.Selected = id
	}
	return state, nil
}
func (s *Store) DecorationSkins567(ctx context.Context, role int64, category byte, cat *catalog.DecorationSkinCatalog567) (DecorationSkinState567, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return DecorationSkinState567{}, e
	}
	defer tx.Rollback()
	return readDecorationSkins567(ctx, tx, role, category, cat)
}
func (s *Store) SelectDecorationSkin567(ctx context.Context, role int64, category byte, id uint32, cat *catalog.DecorationSkinCatalog567) (DecorationSkinState567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return DecorationSkinState567{}, e
	}
	defer tx.Rollback()
	state, e := readDecorationSkins567(ctx, tx, role, category, cat)
	if e != nil {
		return state, e
	}
	if !state.Owns(id) {
		return state, fmt.Errorf("decoration skin is not owned for category")
	}
	if _, e = tx.ExecContext(ctx, decorationSelectionSchema567); e != nil {
		return state, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO decoration_skin_selections_567(character_id,category,skin_id) VALUES(?,?,?) ON CONFLICT(character_id,category) DO UPDATE SET skin_id=excluded.skin_id`, role, category, id); e != nil {
		return state, e
	}
	state.Selected = id
	return state, tx.Commit()
}
