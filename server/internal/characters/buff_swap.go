package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
)

const BuffSkillTarget byte = 50

type BuffSwapRequest struct {
	Skill         uint16
	Target, Space byte
	Slot          uint16
}

func (r BuffSwapRequest) Empty() bool { return r.Space == 50 && r.Slot == 65535 }
func DecodeBuffSwap(b []byte) (BuffSwapRequest, error) {
	if len(b) != 8 && len(b) != 6 {
		return BuffSwapRequest{}, fmt.Errorf("invalid buff request length")
	}
	r := BuffSwapRequest{binary.LittleEndian.Uint16(b), b[2], b[3], binary.LittleEndian.Uint16(b[4:])}
	if !(r.Target <= 26 && r.Target != 11 || r.Target == 50) || r.Space == 50 && !r.Empty() || r.Target == 50 && !r.Empty() {
		return r, fmt.Errorf("invalid buff target or source")
	}
	return r, nil
}

type BuffBinding struct {
	Target byte
	Item   Item
}
type BuffSwapPolicy struct {
	Skill func(uint16) bool
	Item  func(skill uint16, target byte, item Item, flags byte, vaultSlots uint16) bool
}
type BuffSwapState struct {
	Skill    uint16
	Bindings []BuffBinding
}

const buffSwapSchema = `CREATE TABLE IF NOT EXISTS character_buff_swap(character_id INTEGER PRIMARY KEY,skill INTEGER NOT NULL CHECK(skill BETWEEN 0 AND 65535));
CREATE TABLE IF NOT EXISTS character_buff_item(character_id INTEGER NOT NULL,target INTEGER NOT NULL CHECK(target BETWEEN 0 AND 49),item_id INTEGER NOT NULL,template INTEGER NOT NULL,PRIMARY KEY(character_id,target),UNIQUE(character_id,item_id));
CREATE TABLE IF NOT EXISTS migration_buff_receipts(character_id INTEGER PRIMARY KEY);
CREATE TABLE IF NOT EXISTS buff_swap_replay(character_id INTEGER NOT NULL,operation_key TEXT NOT NULL,request_hash BLOB NOT NULL,PRIMARY KEY(character_id,operation_key));
CREATE TRIGGER IF NOT EXISTS buff_swap_item_removed AFTER DELETE ON items BEGIN DELETE FROM character_buff_item WHERE item_id=OLD.id; END;
CREATE TRIGGER IF NOT EXISTS buff_swap_item_changed AFTER UPDATE OF template,character_id ON items WHEN NEW.template<>OLD.template OR NEW.character_id<>OLD.character_id BEGIN DELETE FROM character_buff_item WHERE item_id=OLD.id; END;`

func (s *Store) prepareBuffSwap(ctx context.Context, tx *sql.Tx, role int64) error {
	if _, err := tx.ExecContext(ctx, buffSwapSchema); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')", role).Scan(&exists); err != nil || !exists {
		return fmt.Errorf("buff owner unavailable: %w", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM migration_buff_receipts WHERE character_id=?)", role).Scan(&exists); err != nil || exists {
		return err
	}
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='legacy_character_buff_swap') AND EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='legacy_character_buff_item')").Scan(&exists); err != nil {
		return err
	}
	if exists {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO character_buff_swap SELECT character_id,skill FROM legacy_character_buff_swap WHERE character_id=?", role); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO character_buff_item(character_id,target,item_id,template)
 SELECT b.character_id,b.target,i.id,i.template FROM legacy_character_buff_item b JOIN items i ON i.character_id=b.character_id AND i.origin='csharp-migration:'||b.instance_id
 WHERE b.character_id=? AND b.target BETWEEN 0 AND 26 AND b.target<>11`, role); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO migration_buff_receipts VALUES(?)", role)
	return err
}
func (s *Store) buffContext(ctx context.Context, tx *sql.Tx, role int64) (byte, uint16, error) {
	flags, e := equipmentSlotFlags(ctx, tx, role)
	if e != nil {
		return 0, 0, e
	}
	if e = s.ensureVaultTables(ctx, tx); e != nil {
		return 0, 0, e
	}
	cap, e := s.vaultSlots(ctx, tx, role)
	return flags, cap, e
}
func (s *Store) BuffSwap(ctx context.Context, role int64, p BuffSwapPolicy) (BuffSwapState, error) {
	var out BuffSwapState
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = s.prepareBuffSwap(ctx, tx, role); e != nil {
		return out, e
	}
	e = tx.QueryRowContext(ctx, "SELECT skill FROM character_buff_swap WHERE character_id=?", role).Scan(&out.Skill)
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	if p.Skill == nil || !p.Skill(out.Skill) {
		out.Skill = 0
	}
	// An unregistered character has no item-based buff dependencies. Skill
	// selection remains authoritative; skip the full inventory/clone relation
	// walk only after the legacy migration and validation have completed.
	var hasBindings bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM character_buff_item WHERE character_id=?)", role).Scan(&hasBindings); e != nil {
		return out, e
	}
	if !hasBindings {
		return out, tx.Commit()
	}
	flags, cap, e := s.buffContext(ctx, tx, role)
	if e != nil {
		return out, e
	}
	items, e := inventoryItems(ctx, tx, role)
	if e != nil {
		return out, e
	}
	byID := map[int64]Item{}
	for _, i := range items {
		byID[i.ID] = i
	}
	rows, e := tx.QueryContext(ctx, "SELECT target,item_id,template FROM character_buff_item WHERE character_id=? ORDER BY target", role)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var target byte
		var id int64
		var template uint32
		if e = rows.Scan(&target, &id, &template); e != nil {
			rows.Close()
			return out, e
		}
		i, ok := byID[id]
		if ok && i.Template == template && p.Item != nil && p.Item(out.Skill, target, i, flags, cap) {
			out.Bindings = append(out.Bindings, BuffBinding{target, i})
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
func (s *Store) EditBuffSwap(ctx context.Context, role int64, key string, body []byte, p BuffSwapPolicy) error {
	req, e := DecodeBuffSwap(body)
	if e != nil {
		return e
	}
	if key == "" || len(key) > 128 {
		return fmt.Errorf("invalid buff receipt")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = s.prepareBuffSwap(ctx, tx, role); e != nil {
		return e
	}
	hash := sha256.Sum256(body)
	var old []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash FROM buff_swap_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&old)
	if e == nil {
		if bytes.Equal(old, hash[:]) {
			return nil
		}
		return fmt.Errorf("buff replay conflict")
	}
	if e != sql.ErrNoRows {
		return e
	}
	if p.Skill == nil || !p.Skill(req.Skill) {
		return fmt.Errorf("unsupported or unlearned buff skill")
	}
	var item Item
	if !req.Empty() {
		flags, cap, e := s.buffContext(ctx, tx, role)
		if e != nil {
			return e
		}
		items, e := inventoryItems(ctx, tx, role)
		if e != nil {
			return e
		}
		for _, i := range items {
			if i.Space == req.Space && i.Slot == req.Slot && i.ID > 0 {
				item = i
				break
			}
		}
		if item.ID == 0 || p.Item == nil || !p.Item(req.Skill, req.Target, item, flags, cap) {
			return fmt.Errorf("invalid buff item")
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO character_buff_swap VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET skill=excluded.skill", role, req.Skill); e != nil {
		return e
	}
	if req.Target != 50 {
		if _, e = tx.ExecContext(ctx, "DELETE FROM character_buff_item WHERE character_id=? AND target=?", role, req.Target); e != nil {
			return e
		}
		if !req.Empty() {
			if _, e = tx.ExecContext(ctx, "INSERT INTO character_buff_item VALUES(?,?,?,?)", role, req.Target, item.ID, item.Template); e != nil {
				return e
			}
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO buff_swap_replay VALUES(?,?,?)", role, key, hash[:]); e != nil {
		return e
	}
	return tx.Commit()
}
