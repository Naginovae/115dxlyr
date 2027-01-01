package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"
)

func (s *Store) ExpandAvatarPreset567(ctx context.Context, role int64, slot uint16, key string, identity []byte, now time.Time, check func(uint32, byte, uint32, []byte) (byte, time.Duration, error)) (AvatarPresetState567, error) {
	var st AvatarPresetState567
	if slot == 1 || key == "" || len(identity) == 0 || check == nil {
		return st, fmt.Errorf("invalid preset expansion")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return st, e
	}
	defer tx.Rollback()
	st, e = presetRead567(ctx, tx, role)
	if e != nil {
		return st, e
	}
	h := sha256.Sum256(identity)
	var old []byte
	e = tx.QueryRowContext(ctx, "SELECT digest FROM avatar_preset_receipts_567 WHERE character_id=? AND opkey=?", role, key).Scan(&old)
	if e == nil {
		if !bytes.Equal(old, h[:]) {
			return st, fmt.Errorf("preset receipt conflict")
		}
		return st, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return st, e
	}
	if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS avatar_preset_cooldown_567(character_id INTEGER PRIMARY KEY,next_ms INTEGER NOT NULL)"); e != nil {
		return st, e
	}
	var next int64
	e = tx.QueryRowContext(ctx, "SELECT next_ms FROM avatar_preset_cooldown_567 WHERE character_id=?", role).Scan(&next)
	if e != nil && e != sql.ErrNoRows {
		return st, e
	}
	if now.UnixMilli() < next {
		return st, fmt.Errorf("preset ticket cooldown")
	}
	var level byte
	var id, qty uint32
	var raw []byte
	if e = tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=?", role).Scan(&level); e != nil {
		return st, e
	}
	if e = tx.QueryRowContext(ctx, "SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?", role, slot).Scan(&id, &qty); e != nil {
		return st, e
	}
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='account_vault_stack_state')").Scan(&has); e != nil {
		return st, e
	}
	if has {
		e = tx.QueryRowContext(ctx, "SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=? AND template=?", role, slot, id).Scan(&raw)
		if e != nil && e != sql.ErrNoRows {
			return st, e
		}
	}
	max, delay, e := check(id, level, qty, raw)
	if e != nil || qty == 0 || max > 10 || int(max) <= len(st.Pages) || delay != 5*time.Second {
		return st, fmt.Errorf("preset expansion refused: %v", e)
	}
	if qty == 1 {
		_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, slot, id)
	} else {
		_, e = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=?", qty-1, role, slot, id)
		if e == nil && len(raw) == 212 {
			binary.LittleEndian.PutUint32(raw[6:], qty-1)
			_, e = tx.ExecContext(ctx, "UPDATE account_vault_stack_state SET state=? WHERE character_id=? AND space=0 AND slot=? AND template=?", raw, role, slot, id)
		}
	}
	if e != nil {
		return st, e
	}
	st.Pages = append(st.Pages, AvatarPresetPage567{})
	payload, e := json.Marshal(st)
	if e != nil {
		return st, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_presets_567 VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET state=excluded.state", role, payload); e != nil {
		return st, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_preset_cooldown_567 VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET next_ms=excluded.next_ms", role, now.Add(delay).UnixMilli()); e != nil {
		return st, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_preset_receipts_567 VALUES(?,?,?)", role, key, h[:]); e != nil {
		return st, e
	}
	return st, tx.Commit()
}
