package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

var ErrMoodOwned567 = errors.New("mood already owned")

type MoodState567 struct {
	Owned    []uint16
	Selected uint16
}

const moodSchema567 = `CREATE TABLE IF NOT EXISTS mood_account_567(account TEXT NOT NULL,mood INTEGER NOT NULL,PRIMARY KEY(account,mood));CREATE TABLE IF NOT EXISTS mood_character_567(character_id INTEGER PRIMARY KEY REFERENCES characters(id),mood INTEGER NOT NULL);CREATE TABLE IF NOT EXISTS mood_seed_567(account TEXT PRIMARY KEY,source TEXT NOT NULL);`

func (s *Store) moodPrepare567(ctx context.Context, tx *sql.Tx, role int64, r catalog.MoodRules567) (string, error) {
	var account string
	if r.Source == "" || !r.IDs[0] {
		return account, fmt.Errorf("missing mood source")
	}
	if e := tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&account); e != nil {
		return account, e
	}
	if _, e := tx.ExecContext(ctx, moodSchema567); e != nil {
		return account, e
	}
	var src string
	e := tx.QueryRowContext(ctx, "SELECT source FROM mood_seed_567 WHERE account=?", account).Scan(&src)
	if e == nil {
		if src != r.Source {
			return account, fmt.Errorf("mood source changed")
		}
		return account, nil
	}
	if e != sql.ErrNoRows {
		return account, e
	}
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_account_mood_unlock') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character_mood')").Scan(&has); e != nil {
		return account, e
	}
	if has {
		var oldID, count int64
		if e = tx.QueryRowContext(ctx, `SELECT coalesce(min(l.account_id),0),count(DISTINCT l.account_id) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE c.account=?`, account).Scan(&oldID, &count); e != nil {
			return account, e
		}
		if count == 1 {
			var owners int
			if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT c.account) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE l.account_id=?`, oldID).Scan(&owners); e != nil || owners != 1 {
				return account, fmt.Errorf("ambiguous mood owner")
			}
			rows, e := tx.QueryContext(ctx, "SELECT mood FROM legacy_account_mood_unlock WHERE account_id=?", oldID)
			if e != nil {
				return account, e
			}
			var ids []uint16
			for rows.Next() {
				var id uint16
				if e = rows.Scan(&id); e != nil {
					rows.Close()
					return account, e
				}
				if id != 0 && r.IDs[id] {
					ids = append(ids, id)
				}
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return account, e
			}
			for _, id := range ids {
				if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO mood_account_567(account,mood) VALUES(?,?)", account, id); e != nil {
					return account, e
				}
			}
			if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO mood_character_567(character_id,mood) SELECT c.id,l.mood FROM legacy_character_mood l JOIN characters c ON c.id=l.character_id JOIN mood_account_567 m ON m.account=c.account AND m.mood=l.mood WHERE c.account=?`, account); e != nil {
				return account, e
			}
		} else if count > 1 {
			return account, fmt.Errorf("ambiguous mood account")
		}
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO mood_seed_567(account,source) VALUES(?,?)", account, r.Source)
	return account, e
}
func (s *Store) Mood567(ctx context.Context, role int64, r catalog.MoodRules567, selected *uint16) (MoodState567, error) {
	var out MoodState567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	account, e := s.moodPrepare567(ctx, tx, role, r)
	if e != nil {
		return out, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT mood FROM mood_account_567 WHERE account=? ORDER BY mood", account)
	if e != nil {
		return out, e
	}
	owned := map[uint16]bool{0: true}
	for rows.Next() {
		var m uint16
		if e = rows.Scan(&m); e != nil {
			rows.Close()
			return out, e
		}
		if m != 0 && r.IDs[m] {
			owned[m] = true
			out.Owned = append(out.Owned, m)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if selected != nil {
		if !owned[*selected] {
			return out, fmt.Errorf("mood not owned")
		}
		if *selected == 0 {
			_, e = tx.ExecContext(ctx, "DELETE FROM mood_character_567 WHERE character_id=?", role)
		} else {
			_, e = tx.ExecContext(ctx, "INSERT INTO mood_character_567(character_id,mood) VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET mood=excluded.mood", role, *selected)
		}
		if e != nil {
			return out, e
		}
	}
	e = tx.QueryRowContext(ctx, "SELECT mood FROM mood_character_567 WHERE character_id=?", role).Scan(&out.Selected)
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	if !owned[out.Selected] {
		out.Selected = 0
	}
	return out, tx.Commit()
}
func (s *Store) RegisterMood567(ctx context.Context, role int64, r catalog.MoodRules567, slot uint16, key string, identity []byte, check func(uint32, byte, uint32, []byte) (uint16, error)) (Item, bool, error) {
	i := Item{Slot: slot}
	if key == "" || len(identity) == 0 || check == nil {
		return i, false, fmt.Errorf("invalid mood use")
	}
	h := sha256.Sum256(identity)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return i, false, e
	}
	defer tx.Rollback()
	account, e := s.moodPrepare567(ctx, tx, role, r)
	if e != nil {
		return i, false, e
	}
	var oldHash, reply []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&oldHash, &reply)
	if e == nil {
		if !bytes.Equal(h[:], oldHash) || len(reply) != 8 {
			return i, false, fmt.Errorf("mood replay conflict")
		}
		i.Template = binary.LittleEndian.Uint32(reply)
		i.Quantity = binary.LittleEndian.Uint32(reply[4:])
		return i, true, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return i, false, e
	}
	var lv byte
	if e = tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account=?", role, account).Scan(&lv); e != nil {
		return i, false, e
	}
	if e = tx.QueryRowContext(ctx, "SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?", role, slot).Scan(&i.Template, &i.Quantity); e != nil {
		return i, false, e
	}
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='account_vault_stack_state')").Scan(&has); e != nil {
		return i, false, e
	}
	if has {
		e = tx.QueryRowContext(ctx, "SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=? AND template=?", role, slot, i.Template).Scan(&i.State)
		if e != nil && e != sql.ErrNoRows {
			return i, false, e
		}
	}
	m, e := check(i.Template, lv, i.Quantity, i.State)
	if e != nil || m == 0 || !r.IDs[m] || i.Quantity == 0 {
		return i, false, fmt.Errorf("invalid mood token: %v", e)
	}
	res, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO mood_account_567(account,mood) VALUES(?,?)", account, m)
	if e != nil {
		return i, false, e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return i, false, ErrMoodOwned567
	}
	i.Quantity--
	if i.Quantity == 0 {
		_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, slot, i.Template)
	} else {
		_, e = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=?", i.Quantity, role, slot, i.Template)
		if e == nil && len(i.State) == 212 {
			binary.LittleEndian.PutUint32(i.State[6:], i.Quantity)
			_, e = tx.ExecContext(ctx, "UPDATE account_vault_stack_state SET state=? WHERE character_id=? AND space=0 AND slot=? AND template=?", i.State, role, slot, i.Template)
		}
	}
	if e != nil {
		return i, false, e
	}
	reply = binary.LittleEndian.AppendUint32(nil, i.Template)
	reply = binary.LittleEndian.AppendUint32(reply, i.Quantity)
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", role, key, h[:], reply, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
		return i, false, e
	}
	return i, false, tx.Commit()
}
