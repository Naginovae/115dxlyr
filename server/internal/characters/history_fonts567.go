package characters

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"dnflocal/internal/catalog"
)

const historyFontSchema567 = `
CREATE TABLE IF NOT EXISTS history_fonts_567(
	account TEXT NOT NULL, role INTEGER NOT NULL, skin INTEGER NOT NULL,
	template INTEGER NOT NULL, PRIMARY KEY(account,role,skin));
CREATE TABLE IF NOT EXISTS history_font_selections_567(
	account TEXT NOT NULL, role INTEGER NOT NULL, category INTEGER NOT NULL CHECK(category IN (2,6)),
	skin INTEGER NOT NULL, PRIMARY KEY(account,role,category));`

type FontState567 struct {
	Owned, Account     []uint32
	Normal, Cumulative uint32
	Expiry             map[uint32]uint32
}

func (s FontState567) owns(id uint32) bool {
	return id == catalog.NormalFont567 || id == catalog.CumulativeFont567 || slices.Contains(s.Owned, id) || slices.Contains(s.Account, id)
}

func readFonts567(ctx context.Context, tx *sql.Tx, role int64, known ...func(uint32) bool) (FontState567, error) {
	return readFontsAt567(ctx, tx, role, time.Now(), known...)
}
func readFontsAt567(ctx context.Context, tx *sql.Tx, role int64, now time.Time, known ...func(uint32) bool) (FontState567, error) {
	var empty FontState567
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return empty, err
	}
	state := FontState567{Normal: catalog.NormalFont567, Cumulative: catalog.CumulativeFont567}
	var valid func(uint32) bool
	if len(known) > 0 {
		valid = known[0]
	}
	if valid != nil {
		c, a, e := readFrameFontOwned567(ctx, tx, role, account, 2, valid)
		if e != nil {
			return empty, e
		}
		state.Owned = append(state.Owned, c...)
		state.Account = append(state.Account, a...)
	}
	has, err := skinTable567(ctx, tx, "history_fonts_567")
	if err != nil {
		return empty, err
	}
	if has {
		rows, err := tx.QueryContext(ctx, `SELECT skin FROM history_fonts_567 WHERE account=? AND role=? ORDER BY skin`, account, role)
		if err != nil {
			return empty, err
		}
		for rows.Next() {
			var id uint32
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return empty, err
			}
			if valid == nil || valid(id) {
				state.Owned = append(state.Owned, id)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return empty, err
		}
	}
	state.Owned, state.Account, state.Expiry, err = readTimedFrameFontOwned567(ctx, tx, role, account, 2, valid, now, state.Owned, state.Account)
	if err != nil {
		return empty, err
	}
	state.Owned, state.Account = mergeFrameFontScope567(state.Owned, state.Account)
	for _, category := range []uint32{2, 6} {
		var id uint32
		var set bool
		has, e := skinTable567(ctx, tx, "history_font_selections_567")
		if e != nil {
			return empty, e
		}
		if has {
			e = tx.QueryRowContext(ctx, `SELECT skin FROM history_font_selections_567 WHERE account=? AND role=? AND category=?`, account, role, category).Scan(&id)
			if e != nil && e != sql.ErrNoRows {
				return empty, e
			}
			set = e == nil
		}
		if !set && valid != nil {
			has, e = skinTable567(ctx, tx, "legacy_character_skin_selection")
			if e != nil {
				return empty, e
			}
			if has {
				var b []byte
				e = tx.QueryRowContext(ctx, `SELECT skin_ids FROM legacy_character_skin_selection WHERE character_id=? AND category=?`, role, category).Scan(&b)
				if e != nil && e != sql.ErrNoRows {
					return empty, e
				}
				if e == nil && len(b) == 4 {
					ids, e := frameSkinIDs567(b)
					if e != nil {
						return empty, e
					}
					id = ids[0]
					set = true
				}
			}
		}
		if set && state.owns(id) && (valid == nil || valid(id)) {
			if category == 2 {
				state.Normal = id
			} else {
				state.Cumulative = id
			}
		}
	}
	return state, err
}

// Login only reads existing ownership. First registration creates the tables.
func (s *Store) HistoryFonts567(ctx context.Context, role int64, known ...func(uint32) bool) (FontState567, error) {
	var empty FontState567
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	return readFonts567(ctx, tx, role, known...)
}

// RegisterFont567 resolves the item from the actual bag slot. Unlock and
// consumption commit together, and repeat clicks never spend a second copy.
func (s *Store) RegisterFont567(ctx context.Context, role int64, slot uint16, fonts map[uint32]catalog.HistoryFont567, raid bool) (FontState567, Item, bool, error) {
	var empty FontState567
	var item Item
	if !compatibleBagSlot(catalog.Item{Kind: "[waste]", Stackable: true}, slot) {
		return empty, item, false, fmt.Errorf("invalid damage font slot")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, item, false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, historyFontSchema567); err != nil {
		return empty, item, false, err
	}
	var account string
	var level uint32
	item.Slot = slot
	err = tx.QueryRowContext(ctx, `SELECT c.account,c.level,i.template,i.quantity
		FROM characters c JOIN stackable_items i ON c.id=i.character_id
		WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%' AND i.slot=? AND i.quantity>0`,
		role, slot).Scan(&account, &level, &item.Template, &item.Quantity)
	if err != nil {
		return empty, item, false, err
	}
	f, ok := fonts[item.Template]
	if !ok || level < 1 || raid && f.ExcludeRaid || f.SkinID == 0 || f.SkinID == catalog.NormalFont567 || f.SkinID == catalog.CumulativeFont567 {
		return empty, item, false, fmt.Errorf("unavailable damage font item")
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO history_fonts_567(account,role,skin,template)
		VALUES(?,?,?,?) ON CONFLICT(account,role,skin) DO NOTHING`, account, role, f.SkinID, item.Template)
	if err != nil {
		return empty, item, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return empty, item, false, err
	}
	if n == 1 {
		item, err = consumeMedicine(ctx, tx, role, slot, item.Template)
		if err != nil {
			return empty, item, false, err
		}
	}
	state, err := readFonts567(ctx, tx, role)
	if err != nil {
		return empty, item, false, err
	}
	if err = tx.Commit(); err != nil {
		return empty, item, false, err
	}
	return state, item, n == 1, nil
}

func (s *Store) SelectFont567(ctx context.Context, role int64, category, skin uint32, known ...func(uint32) bool) error {
	if category != 2 && category != 6 || skin == 0 {
		return fmt.Errorf("invalid damage font selection")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, historyFontSchema567); err != nil {
		return err
	}
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return err
	}
	defaultSkin := catalog.NormalFont567
	if category == 6 {
		defaultSkin = catalog.CumulativeFont567
	}
	if skin != defaultSkin {
		state, e := readFonts567(ctx, tx, role, known...)
		if e != nil {
			return e
		}
		owned := state.owns(skin) && skin != catalog.NormalFont567 && skin != catalog.CumulativeFont567
		if !owned {
			return fmt.Errorf("damage font not owned")
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO history_font_selections_567(account,role,category,skin)
		VALUES(?,?,?,?) ON CONFLICT(account,role,category) DO UPDATE SET skin=excluded.skin`, account, role, category, skin)
	if err != nil {
		return err
	}
	return tx.Commit()
}
