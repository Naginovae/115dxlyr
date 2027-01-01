package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"slices"
	"time"
)

const frameFontOwnedSchema567 = `CREATE TABLE IF NOT EXISTS frame_font_owned_567(account TEXT NOT NULL,role INTEGER NOT NULL,page INTEGER NOT NULL CHECK(page IN(0,2)),skin INTEGER NOT NULL,template INTEGER NOT NULL,PRIMARY KEY(account,role,page,skin))`

// Account-wide rows use role=0. Character rows remain scoped by both role
// and actual account to prevent ownership leaks after migration.
func readFrameFontOwned567(ctx context.Context, tx *sql.Tx, role int64, account string, page byte, valid func(uint32) bool) (character, shared []uint32, e error) {
	if valid == nil {
		return nil, nil, nil
	}
	read := func(table, key string, owner int64, into *[]uint32) error {
		if owner <= 0 {
			return nil
		}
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
			if valid(id) {
				*into = append(*into, id)
			}
		}
		return rows.Err()
	}
	if e = read("legacy_character_skin", "character_id", role, &character); e != nil {
		return
	}
	var l int64
	l, e = frameLegacyAccount567(ctx, tx, account)
	if e != nil {
		return
	}
	if e = read("legacy_account_skin", "account_id", l, &shared); e != nil {
		return
	}
	var has bool
	has, e = skinTable567(ctx, tx, "frame_font_owned_567")
	if e != nil || !has {
		return
	}
	rows, err := tx.QueryContext(ctx, "SELECT role,skin FROM frame_font_owned_567 WHERE account=? AND page=? AND role IN (0,?)", account, page, role)
	if err != nil {
		e = err
		return
	}
	defer rows.Close()
	for rows.Next() {
		var owner int64
		var id uint32
		if e = rows.Scan(&owner, &id); e != nil {
			return
		}
		if !valid(id) {
			continue
		}
		if owner == 0 {
			shared = append(shared, id)
		} else {
			character = append(character, id)
		}
	}
	e = rows.Err()
	return
}

// Timed rights are kept separately from pre-existing permanent ownership.
// An expired right remains an auditable row, but is not ownership.
const frameFontTimedSchema567 = `CREATE TABLE IF NOT EXISTS frame_font_timed_567(account TEXT NOT NULL,role INTEGER NOT NULL,page INTEGER NOT NULL CHECK(page IN(0,2)),skin INTEGER NOT NULL,template INTEGER NOT NULL,registered_at INTEGER NOT NULL,expires_at INTEGER NOT NULL CHECK(expires_at>registered_at AND expires_at<4294967295),PRIMARY KEY(account,role,page,skin))`

func readTimedFrameFontOwned567(ctx context.Context, tx *sql.Tx, role int64, account string, page byte, valid func(uint32) bool, now time.Time, character, shared []uint32) ([]uint32, []uint32, map[uint32]uint32, error) {
	var expires map[uint32]uint32
	has, e := skinTable567(ctx, tx, "frame_font_timed_567")
	if e != nil || !has || valid == nil {
		return character, shared, expires, e
	}
	rows, e := tx.QueryContext(ctx, `SELECT role,skin,expires_at FROM frame_font_timed_567 WHERE account=? AND page=? AND role IN(0,?) AND expires_at>? ORDER BY role,skin`, account, page, role, now.Unix())
	if e != nil {
		return nil, nil, nil, e
	}
	defer rows.Close()
	permanent := map[uint32]bool{}
	for _, id := range character {
		permanent[id] = true
	}
	for _, id := range shared {
		permanent[id] = true
	}
	for rows.Next() {
		var owner int64
		var id, until uint32
		if e = rows.Scan(&owner, &id, &until); e != nil {
			return nil, nil, nil, e
		}
		if !valid(id) || permanent[id] {
			continue
		}
		if expires == nil {
			expires = map[uint32]uint32{}
		}
		if until > expires[id] {
			expires[id] = until
		}
		if owner == 0 {
			shared = append(shared, id)
		} else {
			character = append(character, id)
		}
	}
	return character, shared, expires, rows.Err()
}
func (s *Store) RegisterFrameFont567(ctx context.Context, role int64, slot uint16, def catalog.FrameFontUnlock567, frame *catalog.FrameSkinCatalog567, fonts func(uint32) bool, raid bool, now time.Time) (bool, error) {
	if len(def.IDs) == 0 || def.Template == 0 || raid && def.ExcludeRaid || def.Page != 0 && def.Page != 2 || !compatibleBagSlot(catalog.Item{Kind: "[waste]", Stackable: true}, slot) {
		return false, fmt.Errorf("invalid frame/font registration")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return false, e
	}
	var level uint32
	if e = tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account=?", role, account).Scan(&level); e != nil || level < def.Level {
		return false, fmt.Errorf("invalid skin owner level")
	}
	var owned func(uint32) bool
	if def.Page == 0 {
		state, e := readFrameSkinsAt567(ctx, tx, role, frame.Defaults, frame.RaidDefault, frame.Family, now)
		if e != nil {
			return false, e
		}
		owned = state.owns
	} else {
		state, e := readFontsAt567(ctx, tx, role, now, fonts)
		if e != nil {
			return false, e
		}
		owned = state.owns
	}
	for _, id := range def.IDs {
		if owned(id) {
			return false, nil
		}
		if def.Page == 2 && !fonts(id) {
			return false, fmt.Errorf("invalid font")
		}
		if def.Page == 0 {
			if _, ok := frame.Family(id); !ok {
				return false, fmt.Errorf("invalid frame")
			}
		}
	}
	if _, e = tx.ExecContext(ctx, frameFontOwnedSchema567); e != nil {
		return false, e
	}
	owner := role
	if def.Account {
		owner = 0
	}
	if def.PeriodDays != 0 {
		start := now.Unix()
		end := start + int64(def.PeriodDays)*86400
		if start < 0 || end <= start || end >= 4294967295 {
			return false, fmt.Errorf("invalid skin expiration")
		}
		if _, e = tx.ExecContext(ctx, frameFontTimedSchema567); e != nil {
			return false, e
		}
		for _, id := range def.IDs {
			res, err := tx.ExecContext(ctx, `INSERT INTO frame_font_timed_567 VALUES(?,?,?,?,?,?,?) ON CONFLICT(account,role,page,skin) DO UPDATE SET template=excluded.template,registered_at=excluded.registered_at,expires_at=excluded.expires_at WHERE expires_at<=?`, account, owner, def.Page, id, def.Template, start, end, start)
			if err != nil {
				return false, err
			}
			n, err := res.RowsAffected()
			if err != nil || n != 1 {
				return false, fmt.Errorf("skin already active")
			}
		}
	} else {
		for _, id := range def.IDs {
			if _, e = tx.ExecContext(ctx, "INSERT INTO frame_font_owned_567 VALUES(?,?,?,?,?)", account, owner, def.Page, id, def.Template); e != nil {
				return false, e
			}
		}
	}
	if def.CooldownMS != 0 {
		if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS character_item_cooldown(character_id INTEGER NOT NULL,cooldown_key TEXT NOT NULL,until_ms INTEGER NOT NULL,PRIMARY KEY(character_id,cooldown_key))`); e != nil {
			return false, e
		}
		key := fmt.Sprintf("item:%d", def.Template)
		if def.CooldownGroup != 0 {
			key = fmt.Sprintf("group:%d", def.CooldownGroup)
		}
		ms := now.UnixMilli()
		res, e := tx.ExecContext(ctx, `INSERT INTO character_item_cooldown(character_id,cooldown_key,until_ms) VALUES(?,?,?) ON CONFLICT(character_id,cooldown_key) DO UPDATE SET until_ms=excluded.until_ms WHERE until_ms<=?`, role, key, ms+int64(def.CooldownMS), ms)
		if e != nil {
			return false, e
		}
		n, e := res.RowsAffected()
		if e != nil || n != 1 {
			return false, fmt.Errorf("skin use cooldown")
		}
	}
	if _, e = consumeMedicine(ctx, tx, role, slot, def.Template); e != nil {
		return false, e
	}
	return true, tx.Commit()
}
func mergeFrameFontScope567(character, account []uint32) ([]uint32, []uint32) {
	account = frameSkinSort567(account)
	character = frameSkinSort567(character)
	character = slices.DeleteFunc(character, func(id uint32) bool { return slices.Contains(account, id) })
	return character, account
}
