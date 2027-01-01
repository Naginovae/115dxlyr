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

var (
	ErrFatigueFull      = errors.New("fatigue already full")
	ErrFatigueDaily     = errors.New("fatigue potion daily limit/cooldown: daily limit reached")
	ErrMedicineCooldown = errors.New("medicine cooldown active")
	ErrFatigueReplay    = errors.New("fatigue potion request already committed")
)

func (s *Store) OpenFatiguePotions(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS fatigue_potion_uses_v112(character_id INTEGER NOT NULL,template INTEGER NOT NULL,day TEXT NOT NULL,uses INTEGER NOT NULL,last_ms INTEGER NOT NULL,PRIMARY KEY(character_id,template))`)
	return e
}

// Consume and recover inside the same transaction. The caller supplies a rule
// projected from the exact source script, never the request's claimed amount.
func (s *Store) UseFatiguePotion(ctx context.Context, role int64, slot uint16, p catalog.FatiguePotion, dungeon bool, now time.Time, nonAssault ...bool) (item Item, used, limit uint16, err error) {
	return s.UseFatiguePotionOnce(ctx, role, slot, p, dungeon, now, "", nil, nonAssault...)
}

// Replay data stores the requested source slot (not a stale post-use fatigue
// amount). A duplicate can resynchronize the current character/bag state
// without applying recovery or consuming the next item occupying that slot.
func (s *Store) LookupFatiguePotionReplay567(ctx context.Context, role int64, key string, identity []byte) (Item, uint16, uint16, bool, error) {
	if key == "" || len(identity) == 0 {
		return Item{}, 0, 0, false, nil
	}
	hash := sha256.Sum256(identity)
	b, found, e := s.LookupItemUseReplay(ctx, role, "fatigue507:"+key, hash[:])
	if e != nil || !found {
		return Item{}, 0, 0, found, e
	}
	if len(b) != 2 {
		return Item{}, 0, 0, true, fmt.Errorf("invalid fatigue receipt")
	}
	slot := binary.LittleEndian.Uint16(b)
	current := Item{Slot: slot}
	items, e := s.Items(ctx, role)
	if e != nil {
		return current, 0, 0, true, e
	}
	for _, it := range items {
		if it.Space == 0 && it.Slot == slot {
			current = it
			break
		}
	}
	used, limit, e := s.FatigueState(ctx, role)
	return current, used, limit, true, e
}
func (s *Store) UseFatiguePotionOnce(ctx context.Context, role int64, slot uint16, p catalog.FatiguePotion, dungeon bool, now time.Time, key string, identity []byte, nonAssault ...bool) (item Item, used, limit uint16, err error) {
	if key != "" && len(identity) == 0 {
		return item, 0, 0, fmt.Errorf("fatigue request identity missing")
	}
	hash := sha256.Sum256(identity)
	if s.policy.DailyFatigueReset == nil {
		err = fmt.Errorf("fatigue calendar is required")
		return
	}
	validated, e := catalog.ParseFatiguePotion(p.Template, p.Source)
	if e != nil {
		err = e
		return
	}
	p = validated
	if dungeon && (!p.Dungeon || p.AssaultRestricted && (len(nonAssault) != 1 || !nonAssault[0])) || !dungeon && !p.Village {
		err = fmt.Errorf("potion unavailable here")
		return
	}
	if p.Expires != "" {
		expires, e := time.ParseInLocation("2006-01-02 15:04:05", p.Expires, time.FixedZone("China", 8*3600))
		if e != nil || !now.Before(expires) {
			err = fmt.Errorf("potion expired")
			return
		}
	}
	if err = s.RefreshDailyFatigue(ctx, now); err != nil {
		return
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		err = e
		return
	}
	defer tx.Rollback()
	if key != "" {
		var saved, response []byte
		e = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?`, role, "fatigue507:"+key).Scan(&saved, &response)
		if e == nil {
			if !bytes.Equal(saved, hash[:]) || len(response) != 2 {
				return item, 0, 0, fmt.Errorf("fatigue replay identity conflict")
			}
			return item, 0, 0, ErrFatigueReplay
		}
		if e != sql.ErrNoRows {
			return item, 0, 0, e
		}
	}
	var level uint32
	var account string
	if err = tx.QueryRowContext(ctx, `SELECT fatigue_used,fatigue,level,account FROM characters WHERE id=?`, role).Scan(&used, &limit, &level, &account); err != nil {
		return
	}
	if account != "local-stage1" || level < p.MinimumLevel || p.MaximumLevel != 0 && level > p.MaximumLevel {
		err = fmt.Errorf("fatigue potion role/level check failed")
		return
	}
	// The December event medicines require room for the whole dose
	// (remaining fatigue at most 96/126 on a normal 156-point bar).
	if used == 0 || (p.Template == 490044466 || p.Template == 490044731) && used < p.Amount {
		err = ErrFatigueFull
		return
	}
	today := s.policy.DailyFatigueReset.day(now)
	if p.DailyDelete {
		// The cash tooltip requires strictly less than 106 *remaining*
		// fatigue, not a cap inferred from the character's 188-point bonus.
		if used > limit || used < p.Amount || limit-used >= p.MaxRemainingExclusive {
			return item, used, limit, ErrFatigueFull
		}
		current, _, e := dailyCashFatiguePurchase567(ctx, tx, role, account, today)
		if e != nil {
			return item, used, limit, e
		}
		if !current {
			return item, used, limit, fmt.Errorf("daily cash fatigue potion expired or purchase source unavailable")
		}
		var count, quantity int
		if e = tx.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=?`, role, p.Template).Scan(&count, &quantity); e != nil {
			return item, used, limit, e
		}
		if count != 1 || quantity != 1 {
			return item, used, limit, fmt.Errorf("ambiguous daily cash fatigue copy")
		}
	}
	var day string
	var uses uint32
	var last int64
	err = tx.QueryRowContext(ctx, `SELECT day,uses,last_ms FROM fatigue_potion_uses_v112 WHERE character_id=? AND template=?`, role, p.Template).Scan(&day, &uses, &last)
	if err != nil && err != sql.ErrNoRows {
		return
	}
	err = nil
	if day > today || last > now.UnixMilli() {
		err = fmt.Errorf("fatigue potion clock moved backwards")
		return
	}
	if day < today {
		uses = 0
	}
	if p.DailyUses != 0 && uses >= p.DailyUses {
		err = ErrFatigueDaily
		return
	}
	if last != 0 && now.UnixMilli()-last < int64(p.CooldownMS) {
		err = ErrMedicineCooldown
		return
	}
	item, err = consumeMedicine(ctx, tx, role, slot, p.Template)
	if err != nil {
		return
	}
	if p.Amount >= used {
		used = 0
	} else {
		used -= p.Amount
	}
	if _, err = tx.ExecContext(ctx, `UPDATE characters SET fatigue_used=? WHERE id=?`, used, role); err != nil {
		return
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO fatigue_potion_uses_v112 VALUES(?,?,?,?,?) ON CONFLICT(character_id,template) DO UPDATE SET day=excluded.day,uses=excluded.uses,last_ms=excluded.last_ms`, role, p.Template, today, uses+1, now.UnixMilli()); err != nil {
		return
	}
	if key != "" {
		response := binary.LittleEndian.AppendUint16(nil, slot)
		if _, err = tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)`, role, "fatigue507:"+key, hash[:], response, now.UTC().Format(time.RFC3339Nano)); err != nil {
			return
		}
	}
	err = tx.Commit()
	return
}
