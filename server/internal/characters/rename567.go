package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

const renameCooldown567 = 90 * 86400
const renameReservation567 = 180 * 86400

var ErrRenameCooldown567 = errors.New("character rename cooldown")

type RenameRequest567 struct {
	OldName, NewName []byte
	Slot             uint16
}
type RenameResult567 struct {
	Name          string
	Remaining     uint32
	Template      uint32
	CooldownUntil int64
	Replay        bool
}
type renameQuery567 interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func nameReserved567(ctx context.Context, q renameQuery567, name string, now time.Time) (bool, error) {
	for _, t := range []string{"released_character_name_567", "legacy_released_character_name"} {
		var exists bool
		if e := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name=?)", t).Scan(&exists); e != nil {
			return false, e
		}
		if exists {
			var found bool
			if e := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+t+" WHERE name=? COLLATE NOCASE AND reusable_at>?)", name, now.Unix()).Scan(&found); e != nil || found {
				return found, e
			}
		}
	}
	return false, nil
}

// Import the actual old rename times and released-name reservations once.
func (s *Store) EnableRename567(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS character_rename_clock_567(character_id INTEGER PRIMARY KEY REFERENCES characters(id),renamed_at INTEGER NOT NULL);CREATE TABLE IF NOT EXISTS released_character_name_567(name TEXT PRIMARY KEY COLLATE NOCASE,reusable_at INTEGER NOT NULL);CREATE TABLE IF NOT EXISTS rename_seed_567(id INTEGER PRIMARY KEY CHECK(id=1));`); e != nil {
		return e
	}
	var seeded bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM rename_seed_567 WHERE id=1)").Scan(&seeded); e != nil {
		return e
	}
	if seeded {
		return tx.Commit()
	}
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character')").Scan(&has); e != nil {
		return e
	}
	if has {
		if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO character_rename_clock_567(character_id,renamed_at) SELECT c.id,l.renamed_at FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE c.account='local-stage1' AND l.renamed_at>0`); e != nil {
			return e
		}
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_released_character_name')").Scan(&has); e != nil {
		return e
	}
	if has {
		if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO released_character_name_567(name,reusable_at) SELECT name,reusable_at FROM legacy_released_character_name WHERE reusable_at>0`); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO rename_seed_567(id) VALUES(1)"); e != nil {
		return e
	}
	return tx.Commit()
}
func validRename567(name string, raw []byte) bool {
	return len(raw) >= 1 && len(raw) <= 12 && ValidName(name) && !strings.ContainsAny(name, "%\\\"'<> &*-_|~.,:;`") && !strings.Contains(strings.ToLower(name), "stdnf")
}

// Verified source callback only sees the actual selected stack and level inside the transaction.
func (s *Store) RenameCharacter567(ctx context.Context, role int64, req RenameRequest567, key string, identity []byte, now time.Time, check func(item uint32, level byte, quantity uint32, state []byte) error) (RenameResult567, error) {
	var out RenameResult567
	if role <= 0 || key == "" || len(identity) == 0 || req.Slot < 9 || req.Slot > 288 || check == nil {
		return out, fmt.Errorf("invalid rename request")
	}
	replacement, e := decodeName(req.NewName)
	if e != nil || !validRename567(replacement, req.NewName) {
		return out, fmt.Errorf("invalid replacement name")
	}
	h := sha256.Sum256(identity)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	var current string
	var level byte
	if e = tx.QueryRowContext(ctx, "SELECT name,level FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&current, &level); e != nil {
		return out, e
	}
	var prevHash, prevReply []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&prevHash, &prevReply)
	if e == nil {
		if !bytes.Equal(prevHash, h[:]) || len(prevReply) != 8 || current != replacement {
			return out, fmt.Errorf("rename replay conflict")
		}
		out = RenameResult567{Name: current, Template: binary.LittleEndian.Uint32(prevReply), Remaining: binary.LittleEndian.Uint32(prevReply[4:]), Replay: true}
		return out, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	old, e := EncodeName(current)
	if e != nil || !bytes.Equal(old, req.OldName) || strings.EqualFold(current, replacement) {
		return out, fmt.Errorf("stale or unchanged name")
	}
	var last int64
	e = tx.QueryRowContext(ctx, "SELECT renamed_at FROM character_rename_clock_567 WHERE character_id=?", role).Scan(&last)
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	if last > 0 && last+renameCooldown567 > now.Unix() {
		out.CooldownUntil = last + renameCooldown567
		return out, ErrRenameCooldown567
	}
	var used bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE name_key=? AND id<>?)", strings.ToLower(replacement), role).Scan(&used); e != nil || used {
		return out, fmt.Errorf("name already in use")
	}
	if reserved, e := nameReserved567(ctx, tx, replacement, now); e != nil || reserved {
		return out, fmt.Errorf("name reserved")
	}
	var template, qty uint32
	if e = tx.QueryRowContext(ctx, "SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?", role, req.Slot).Scan(&template, &qty); e != nil {
		return out, e
	}
	var state []byte
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='account_vault_stack_state')").Scan(&has); e != nil {
		return out, e
	}
	if has {
		e = tx.QueryRowContext(ctx, "SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=? AND template=?", role, req.Slot, template).Scan(&state)
		if e != nil && e != sql.ErrNoRows {
			return out, e
		}
	}
	if e = check(template, level, qty, state); e != nil || qty == 0 {
		return out, fmt.Errorf("rename ticket unavailable: %v", e)
	}
	if qty == 1 {
		_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, req.Slot, template)
	} else {
		_, e = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=?", qty-1, role, req.Slot, template)
		if e == nil && len(state) == 212 {
			binary.LittleEndian.PutUint32(state[6:], qty-1)
			_, e = tx.ExecContext(ctx, "UPDATE account_vault_stack_state SET state=? WHERE character_id=? AND space=0 AND slot=? AND template=?", state, role, req.Slot, template)
		}
	}
	if e != nil {
		return out, e
	}
	res, e := tx.ExecContext(ctx, "UPDATE characters SET name=?,name_key=? WHERE id=? AND account='local-stage1' AND name=?", replacement, strings.ToLower(replacement), role, current)
	if e != nil {
		return out, e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return out, fmt.Errorf("rename race")
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO character_rename_clock_567(character_id,renamed_at) VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET renamed_at=excluded.renamed_at", role, now.Unix()); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO released_character_name_567(name,reusable_at) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET reusable_at=max(reusable_at,excluded.reusable_at)", current, now.Unix()+renameReservation567); e != nil {
		return out, e
	}
	reply := binary.LittleEndian.AppendUint32(nil, template)
	reply = binary.LittleEndian.AppendUint32(reply, qty-1)
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", role, key, h[:], reply, now.UTC().Format(time.RFC3339Nano)); e != nil {
		return out, e
	}
	out = RenameResult567{Name: replacement, Remaining: qty - 1, Template: template}
	return out, tx.Commit()
}
