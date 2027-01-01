package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"slices"
	"time"
)

type DisguiseToyState567 struct{ Character, Account []uint32 }

func (s DisguiseToyState567) Owns(id uint32) bool {
	return slices.Contains(s.Character, id) || slices.Contains(s.Account, id)
}

const disguiseSchema567 = `CREATE TABLE IF NOT EXISTS disguise_toys_567(character_id INTEGER NOT NULL REFERENCES characters(id),item_id INTEGER NOT NULL,PRIMARY KEY(character_id,item_id));CREATE TABLE IF NOT EXISTS disguise_toy_cooldown_567(character_id INTEGER NOT NULL,item_id INTEGER NOT NULL,until_ms INTEGER NOT NULL,PRIMARY KEY(character_id,item_id));`

func readDisguiseToys567(ctx context.Context, tx *sql.Tx, role int64, eligible func(uint32) bool) (DisguiseToyState567, error) {
	var s DisguiseToyState567
	if eligible == nil {
		return s, fmt.Errorf("missing disguise catalog")
	}
	acc, e := accountForCera(ctx, tx, role)
	if e != nil {
		return s, e
	}
	load := func(table, key, col string, owner int64, into *[]uint32) error {
		has, e := skinTable567(ctx, tx, table)
		if e != nil || !has {
			return e
		}
		rows, e := tx.QueryContext(ctx, "SELECT DISTINCT "+col+" FROM "+table+" WHERE "+key+"=? AND "+col+" BETWEEN 1 AND 4294967294", owner)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			if e = rows.Scan(&id); e != nil {
				return e
			}
			if eligible(id) {
				*into = append(*into, id)
			}
		}
		return rows.Err()
	}
	if e = load("legacy_character_skin", "character_id", "skin_id", role, &s.Character); e != nil {
		return s, e
	}
	if e = load("disguise_toys_567", "character_id", "item_id", role, &s.Character); e != nil {
		return s, e
	}
	legacy, e := frameLegacyAccount567(ctx, tx, acc)
	if e != nil {
		return s, e
	}
	if legacy > 0 {
		if e = load("legacy_account_skin", "account_id", "skin_id", legacy, &s.Account); e != nil {
			return s, e
		}
	}
	s.Account = frameSkinSort567(s.Account)
	s.Character = frameSkinSort567(s.Character)
	s.Character = slices.DeleteFunc(s.Character, func(id uint32) bool { return slices.Contains(s.Account, id) })
	return s, nil
}
func (s *Store) DisguiseToys567(ctx context.Context, role int64, eligible func(uint32) bool) (DisguiseToyState567, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return DisguiseToyState567{}, e
	}
	defer tx.Rollback()
	return readDisguiseToys567(ctx, tx, role, eligible)
}
func (s *Store) RegisterDisguiseToy567(ctx context.Context, role int64, slot uint16, key string, identity []byte, eligible func(uint32) bool, check func(uint32, byte, uint32, []byte) (catalog.DisguiseToy567, error)) (Item, bool, error) {
	i := Item{Slot: slot}
	if slot < 3 || key == "" || len(identity) == 0 || eligible == nil || check == nil {
		return i, false, fmt.Errorf("invalid disguise registration")
	}
	h := sha256.Sum256(identity)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return i, false, e
	}
	defer tx.Rollback()
	acc, e := accountForCera(ctx, tx, role)
	if e != nil {
		return i, false, e
	}
	var oldHash, reply []byte
	e = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?`, role, key).Scan(&oldHash, &reply)
	if e == nil {
		if !bytes.Equal(oldHash, h[:]) || len(reply) != 8 {
			return i, false, fmt.Errorf("disguise replay conflict")
		}
		i.Template = binary.LittleEndian.Uint32(reply)
		i.Quantity = binary.LittleEndian.Uint32(reply[4:])
		return i, true, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return i, false, e
	}
	var lv byte
	if e = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account=?`, role, acc).Scan(&lv); e != nil {
		return i, false, e
	}
	if e = tx.QueryRowContext(ctx, `SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?`, role, slot).Scan(&i.Template, &i.Quantity); e != nil {
		return i, false, e
	}
	has, e := skinTable567(ctx, tx, "account_vault_stack_state")
	if e != nil {
		return i, false, e
	}
	if has {
		e = tx.QueryRowContext(ctx, `SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=? AND template=?`, role, slot, i.Template).Scan(&i.State)
		if e != nil && e != sql.ErrNoRows {
			return i, false, e
		}
	}
	if len(i.State) != 0 && (len(i.State) != 212 || binary.LittleEndian.Uint32(i.State[2:]) != i.Template || binary.LittleEndian.Uint32(i.State[6:]) != i.Quantity) {
		return i, false, fmt.Errorf("invalid disguise instance")
	}
	if _, e = check(i.Template, lv, i.Quantity, i.State); e != nil || i.Quantity == 0 || !eligible(i.Template) {
		return i, false, fmt.Errorf("invalid disguise source: %v", e)
	}
	state, e := readDisguiseToys567(ctx, tx, role, eligible)
	if e != nil {
		return i, false, e
	}
	if state.Owns(i.Template) {
		return i, false, ErrDecorationSkinOwned567
	}
	if _, e = tx.ExecContext(ctx, disguiseSchema567); e != nil {
		return i, false, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO disguise_toys_567(character_id,item_id) VALUES(?,?)`, role, i.Template); e != nil {
		return i, false, e
	}
	i.Quantity--
	if i.Quantity == 0 {
		_, e = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?`, role, slot, i.Template)
		if e == nil && has {
			_, e = tx.ExecContext(ctx, `DELETE FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=? AND template=?`, role, slot, i.Template)
		}
	} else {
		_, e = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=?`, i.Quantity, role, slot, i.Template)
		if e == nil && len(i.State) == 212 {
			binary.LittleEndian.PutUint32(i.State[6:], i.Quantity)
			_, e = tx.ExecContext(ctx, `UPDATE account_vault_stack_state SET state=? WHERE character_id=? AND space=0 AND slot=? AND template=?`, i.State, role, slot, i.Template)
		}
	}
	if e != nil {
		return i, false, e
	}
	reply = binary.LittleEndian.AppendUint32(nil, i.Template)
	reply = binary.LittleEndian.AppendUint32(reply, i.Quantity)
	if _, e = tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)`, role, key, h[:], reply, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
		return i, false, e
	}
	return i, false, tx.Commit()
}

// The current session owns the active appearance timer; the DB only records
// actual possession and persisted cooldown. A forged form cannot become active.
func (s *Store) UseDisguiseToy567(ctx context.Context, role int64, item uint32, kind byte, form uint32, job string, r catalog.DisguiseToy567, eligible func(uint32) bool, now time.Time, key string, identity []byte) (time.Time, bool, error) {
	var zero time.Time
	f, ok := r.Form(kind, form)
	if !ok || item == 0 || key == "" || len(identity) != 16 {
		return zero, false, fmt.Errorf("invalid collected disguise form")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return zero, false, e
	}
	defer tx.Rollback()
	state, e := readDisguiseToys567(ctx, tx, role, eligible)
	if e != nil || !state.Owns(item) {
		return zero, false, fmt.Errorf("disguise not owned: %v", e)
	}
	var lv int
	if e = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=?`, role).Scan(&lv); e != nil || !r.Eligible(lv, job) {
		return zero, false, fmt.Errorf("disguise eligibility: %v", e)
	}
	h := sha256.Sum256(identity)
	var stored, reply []byte
	e = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?`, role, key).Scan(&stored, &reply)
	if e == nil {
		if !bytes.Equal(stored, h[:]) || len(reply) != 8 {
			return zero, false, fmt.Errorf("disguise activation replay conflict")
		}
		return time.UnixMilli(int64(binary.LittleEndian.Uint64(reply))), true, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return zero, false, e
	}
	if _, e = tx.ExecContext(ctx, disguiseSchema567); e != nil {
		return zero, false, e
	}
	var until int64
	e = tx.QueryRowContext(ctx, `SELECT until_ms FROM disguise_toy_cooldown_567 WHERE character_id=? AND item_id=?`, role, item).Scan(&until)
	if e != nil && e != sql.ErrNoRows {
		return zero, false, e
	}
	if now.UnixMilli() < until {
		return zero, false, fmt.Errorf("disguise on cooldown")
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO disguise_toy_cooldown_567(character_id,item_id,until_ms) VALUES(?,?,?) ON CONFLICT(character_id,item_id) DO UPDATE SET until_ms=excluded.until_ms`, role, item, now.UnixMilli()+int64(r.CooldownMS)); e != nil {
		return zero, false, e
	}
	expires := now.Add(time.Duration(f.Seconds) * time.Second)
	reply = binary.LittleEndian.AppendUint64(nil, uint64(expires.UnixMilli()))
	if _, e = tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)`, role, key, h[:], reply, now.UTC().Format(time.RFC3339Nano)); e != nil {
		return zero, false, e
	}
	return expires, false, tx.Commit()
}
