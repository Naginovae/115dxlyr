package characters

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"time"
)

type WeaponImprintCommit567 struct {
	Role, TargetID                              int64
	TargetSpace                                 byte
	TargetSlot, TicketSlot, Durability          uint16
	TargetTemplate, TicketTemplate, TicketCount uint32
	RawBefore, CoreBefore                       []byte
	Key                                         string
	Hash                                        []byte
	NowMS                                       int64
}
type WeaponImprintResult567 struct {
	Response []byte
	Replayed bool
	UntilMS  int64
}

func imprintTicket567(id uint32) bool {
	switch id {
	case 490028417, 490035586, 490038614, 490040532, 490043407:
		return true
	}
	return false
}

// The 212-byte imported state field +208 is the previous original C# source's
// verified coupon identity and already populated in the actual migrated save.
// Candidate only: caller validates current PVF and occupation before invoking.
func (s *Store) CommitWeaponImprint567(ctx context.Context, c WeaponImprintCommit567) (WeaponImprintResult567, error) {
	var out WeaponImprintResult567
	le := binary.LittleEndian
	if c.Role <= 0 || c.TargetID <= 0 || c.TargetTemplate == 0 || !imprintTicket567(c.TicketTemplate) || c.TicketCount == 0 || c.NowMS <= 0 || c.Key == "" || len(c.Hash) != 32 || len(c.CoreBefore) != 212 || le.Uint32(c.CoreBefore[2:]) != c.TargetTemplate || le.Uint16(c.CoreBefore[11:]) != c.Durability || c.TargetSpace != 0 && c.TargetSpace != 3 || c.TargetSpace == 0 && c.TargetSlot == c.TicketSlot || len(c.RawBefore) != 0 && len(c.RawBefore) != 212 {
		return out, fmt.Errorf("invalid weapon imprint commit")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = accountForCera(ctx, tx, c.Role); e != nil {
		return out, e
	}
	var storedHash, response []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", c.Role, c.Key).Scan(&storedHash, &response)
	if e == nil {
		if !bytes.Equal(storedHash, c.Hash) {
			return out, fmt.Errorf("imprint replay mismatch")
		}
		return WeaponImprintResult567{Response: response, Replayed: true}, nil
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	var raw []byte
	var durability uint16
	e = tx.QueryRowContext(ctx, "SELECT i.durability,g.state FROM items i LEFT JOIN item_growth g ON i.id=g.item_id AND i.character_id=g.character_id WHERE i.character_id=? AND i.id=? AND i.space=? AND i.slot=? AND i.template=?", c.Role, c.TargetID, c.TargetSpace, c.TargetSlot, c.TargetTemplate).Scan(&durability, &raw)
	if e != nil || durability != c.Durability || !bytes.Equal(raw, c.RawBefore) {
		return out, fmt.Errorf("imprint weapon changed: %v", e)
	}
	// Persisted bytes must not be regenerated or copied from a cosmetic weapon.
	core := append([]byte(nil), c.CoreBefore...)
	if len(raw) == 212 {
		core = append([]byte(nil), raw...)
	}
	if le.Uint32(core[2:]) != c.TargetTemplate || le.Uint32(core[208:]) == c.TicketTemplate {
		return out, fmt.Errorf("same imprint or invalid weapon core")
	}
	if prior := le.Uint32(core[208:]); prior != 0 && !imprintTicket567(prior) {
		return out, fmt.Errorf("unrecognized existing imprint; preserving it")
	}
	var qty uint32
	e = tx.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=?", c.Role, c.TicketSlot, c.TicketTemplate).Scan(&qty)
	if e != nil || qty != c.TicketCount {
		return out, fmt.Errorf("reusable imprint coupon changed: %v", e)
	}
	group := fmt.Sprintf("weapon-imprint:%d", c.TicketTemplate)
	if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS character_item_cooldown(character_id INTEGER NOT NULL,cooldown_key TEXT NOT NULL,until_ms INTEGER NOT NULL,PRIMARY KEY(character_id,cooldown_key))"); e != nil {
		return out, e
	}
	var until int64
	e = tx.QueryRowContext(ctx, "SELECT coalesce(max(until_ms),0) FROM character_item_cooldown WHERE character_id=? AND cooldown_key=?", c.Role, group).Scan(&until)
	if e != nil {
		return out, e
	}
	has, e := skinTable567(ctx, tx, "legacy_character_item_cooldown")
	if e != nil {
		return out, e
	}
	if has {
		var legacy int64
		e = tx.QueryRowContext(ctx, "SELECT coalesce(max(until_ms),0) FROM legacy_character_item_cooldown WHERE character_id=? AND cooldown_key=?", c.Role, group).Scan(&legacy)
		if e != nil {
			return out, e
		}
		if legacy > until {
			until = legacy
		}
	}
	if until > c.NowMS {
		return WeaponImprintResult567{UntilMS: until}, fmt.Errorf("weapon imprint cooldown")
	}
	le.PutUint32(core[208:], c.TicketTemplate)
	now := time.UnixMilli(c.NowMS).UTC().Format(time.RFC3339Nano)
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?) ON CONFLICT(item_id) DO UPDATE SET state=excluded.state,updated_at=excluded.updated_at", c.TargetID, c.Role, core, now); e != nil {
		return out, e
	}
	until = c.NowMS + 86400000
	if _, e = tx.ExecContext(ctx, "INSERT INTO character_item_cooldown(character_id,cooldown_key,until_ms) VALUES(?,?,?) ON CONFLICT(character_id,cooldown_key) DO UPDATE SET until_ms=excluded.until_ms", c.Role, group, until); e != nil {
		return out, e
	}
	ack := make([]byte, 8)
	ack[0] = 1
	le.PutUint32(ack[1:], c.TicketTemplate)
	ack[5] = c.TargetSpace
	le.PutUint16(ack[6:], c.TargetSlot)
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", c.Role, c.Key, c.Hash, ack, now); e != nil {
		return out, e
	}
	return WeaponImprintResult567{Response: ack, UntilMS: until}, tx.Commit()
}
