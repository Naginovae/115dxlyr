package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"dnflocal/internal/catalog"
)

const proficiencySchema567 = `CREATE TABLE IF NOT EXISTS character_proficiency_567(
 character_id INTEGER PRIMARY KEY, level INTEGER NOT NULL CHECK(level>=0), experience INTEGER NOT NULL CHECK(experience>=0));`

func readProficiency567(ctx context.Context, tx *sql.Tx, role int64, rules catalog.Proficiency567) (catalog.ProficiencyState567, error) {
	var out catalog.ProficiencyState567
	if _, err := accountForCera(ctx, tx, role); err != nil {
		return out, err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='character_proficiency_567')").Scan(&exists); err != nil {
		return out, err
	}
	found := false
	if exists {
		err := tx.QueryRowContext(ctx, `SELECT level,experience FROM character_proficiency_567 WHERE character_id=?`, role).Scan(&out.Level, &out.Experience)
		if err != nil && err != sql.ErrNoRows {
			return out, err
		}
		found = err == nil
	}
	if !found {
		// Prior storage is archived, not overwritten. A migrated role's original
		// progress remains readable until its first successful native capsule use.
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='legacy_character_proficiency')").Scan(&exists); err != nil {
			return out, err
		}
		if exists {
			var count int
			err := tx.QueryRowContext(ctx, `SELECT count(*),coalesce(max(level),0),coalesce(max(experience),0) FROM legacy_character_proficiency WHERE character_id=?`, role).Scan(&count, &out.Level, &out.Experience)
			if err != nil {
				return out, err
			}
			if count > 1 {
				return out, fmt.Errorf("conflicting archived proficiency rows")
			}
			found = count == 1
		}
	}
	if !found {
		out = catalog.ProficiencyState567{Level: 1}
	}
	return out, rules.Validate(out)
}

// Proficiency567 has no write side effects. New roles and migrated roles
// without history use the original C# default level 1, experience zero.
func (s *Store) Proficiency567(ctx context.Context, role int64, rules catalog.Proficiency567) (catalog.ProficiencyState567, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return catalog.ProficiencyState567{}, err
	}
	defer tx.Rollback()
	return readProficiency567(ctx, tx, role, rules)
}

type ProficiencyUse567 struct {
	State    catalog.ProficiencyState567
	Source   Item
	Response []byte
	Replayed bool
}

// UseProficiency567 accepts the original sixteen-byte C30 semantic body.
// The opcode is gated separately until the actual 56.7 client is observed.
// Receipt, capsule quantity and proficiency progress commit under one write
// lock; a repeating packet never consumes another stack or grants XP twice.
func (s *Store) UseProficiency567(ctx context.Context, role int64, key string, body []byte, rules catalog.Proficiency567, resolve func(uint32) (catalog.ProficiencyCapsule567, bool)) (ProficiencyUse567, error) {
	var out ProficiencyUse567
	fail := func(msg string) (ProficiencyUse567, error) { return out, fmt.Errorf("%s", msg) }
	if role <= 0 || key == "" || len(key) > 512 || len(body) != 16 || resolve == nil {
		return fail("invalid proficiency request")
	}
	slot, count := binary.LittleEndian.Uint16(body), uint32(body[2])
	if count == 0 || slot > 32767 || !compatibleBagSlot(catalog.Item{Kind: "[etc]", Stackable: true}, slot) || !bytes.Equal(body[3:], make([]byte, 13)) {
		return fail("invalid proficiency capsule slot/count")
	}
	hash := sha256.Sum256(body)
	key = "proficiency-567:" + key
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if _, err = accountForCera(ctx, tx, role); err != nil {
		return out, err
	}
	// Reserve receipt before reading the bag. An identical retry is recognized
	// even after the last capsule was consumed or that slot was reused.
	res, err := tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at)
 VALUES(?,?,?,x'',?) ON CONFLICT(character_id,operation_key) DO NOTHING`, role, key, hash[:], time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return out, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return out, err
	}
	if n == 0 {
		var oldHash, ack []byte
		err = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?`, role, key).Scan(&oldHash, &ack)
		if err != nil {
			return out, err
		}
		if !bytes.Equal(oldHash, hash[:]) || len(ack) != 16 || ack[0] != 1 || binary.LittleEndian.Uint16(ack[1:3]) != slot || ack[3] != 0x1a {
			return fail("proficiency replay conflicts with previous operation")
		}
		current, err := readProficiency567(ctx, tx, role, rules)
		if err != nil {
			return out, err
		}
		src, found, err := bagItem(ctx, tx, role, slot)
		if err != nil {
			return out, err
		}
		if !found {
			src = Item{Slot: slot}
		}
		if err = tx.Commit(); err != nil {
			return out, err
		}
		return ProficiencyUse567{State: current, Source: src, Response: append([]byte(nil), ack...), Replayed: true}, nil
	}
	var level uint32
	if err = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=?`, role).Scan(&level); err != nil {
		return out, err
	}
	src, found, err := bagItem(ctx, tx, role, slot)
	if err != nil {
		return out, err
	}
	if !found || src.ID != 0 || src.Quantity < count {
		return fail("missing proficiency capsule or insufficient stack")
	}
	capsule, ok := resolve(src.Template)
	if !ok || capsule.Template != src.Template || !capsule.AllowsLevel(level) || capsule.Experience > math.MaxInt64/uint64(count) {
		return fail("item or character level is not eligible for proficiency capsule")
	}
	before, err := readProficiency567(ctx, tx, role, rules)
	if err != nil {
		return out, err
	}
	next, err := rules.Apply(before, capsule.Experience*uint64(count))
	if err != nil {
		return out, err
	}
	if before == next {
		return fail("proficiency already at maximum")
	}
	if _, err = tx.ExecContext(ctx, proficiencySchema567); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO character_proficiency_567(character_id,level,experience) VALUES(?,?,?)
 ON CONFLICT(character_id) DO UPDATE SET level=excluded.level,experience=excluded.experience`, role, next.Level, next.Experience); err != nil {
		return out, err
	}
	// Ownership and actual slot quantity are checked in the same transaction.
	if src.Quantity == count {
		res, err = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=?`, role, slot, src.Template, src.Quantity)
	} else {
		res, err = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=quantity-? WHERE character_id=? AND slot=? AND template=? AND quantity=?`, count, role, slot, src.Template, src.Quantity)
	}
	if err != nil {
		return out, err
	}
	n, err = res.RowsAffected()
	if err != nil {
		return out, err
	}
	if n != 1 {
		return fail("proficiency source changed before commit")
	}
	src.Quantity -= count
	ack := make([]byte, 16)
	ack[0] = 1
	binary.LittleEndian.PutUint16(ack[1:3], slot)
	ack[3] = 0x1a
	if _, err = tx.ExecContext(ctx, `UPDATE item_use_replay SET response=? WHERE character_id=? AND operation_key=?`, ack, role, key); err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	return ProficiencyUse567{State: next, Source: src, Response: ack}, nil
}
