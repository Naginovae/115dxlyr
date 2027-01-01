package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
)

type OathReinforceState567 struct {
	Level   uint32
	Choices [9]byte
}

func (s OathReinforceState567) Wire() []byte {
	out := make([]byte, 11)
	out[0] = byte(s.Level)
	copy(out[2:], s.Choices[:])
	return out
}

const oathUpgradeReceipts567 = `CREATE TABLE IF NOT EXISTS oath_upgrade_receipts567(character_id INTEGER NOT NULL,level INTEGER NOT NULL,source TEXT NOT NULL,request_hash BLOB NOT NULL,response BLOB NOT NULL,PRIMARY KEY(character_id,level))`

func readOathReinforce567(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, role int64) (OathReinforceState567, error) {
	var out OathReinforceState567
	var b []byte
	var src string
	e := q.QueryRowContext(ctx, `SELECT o.level,o.choices,o.source FROM character_oath_reinforce567 o JOIN characters c ON c.id=o.character_id WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%'`, role).Scan(&out.Level, &b, &src)
	if e == sql.ErrNoRows {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if src != catalog.LateQuestResourceSource || out.Level > 9 || len(b) != 9 {
		return out, fmt.Errorf("invalid native oath reinforcement state")
	}
	copy(out.Choices[:], b)
	return out, nil
}
func (s *Store) ReadOathReinforce567(ctx context.Context, role int64) (OathReinforceState567, error) {
	return readOathReinforce567(ctx, s.db, role)
}
func oathEquipped567(ctx context.Context, tx *sql.Tx, role int64, groups *catalog.OathSelections) (string, error) {
	var account string
	var level byte
	var worn uint32
	e := tx.QueryRowContext(ctx, `SELECT c.account,c.level,i.template FROM characters c JOIN items i ON i.character_id=c.id WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%' AND i.space=3 AND i.slot=49`, role).Scan(&account, &level, &worn)
	if e != nil || level < 115 || groups == nil {
		return "", fmt.Errorf("oath reinforcement requires equipped source oath")
	}
	group, _ := groups.Group(worn)
	if group == 0 {
		return "", fmt.Errorf("invalid equipped oath template")
	}
	return account, nil
}
func persistOathReinforce567(ctx context.Context, tx *sql.Tx, role int64, old, next OathReinforceState567) error {
	r, e := tx.ExecContext(ctx, `INSERT INTO character_oath_reinforce567 VALUES(?,?,?,?) ON CONFLICT(character_id) DO UPDATE SET level=excluded.level,choices=excluded.choices WHERE source=excluded.source AND level=? AND choices=?`, role, catalog.LateQuestResourceSource, next.Level, next.Choices[:], old.Level, old.Choices[:])
	if e != nil {
		return e
	}
	if n, e := r.RowsAffected(); e != nil || n != 1 {
		return fmt.Errorf("oath reinforcement state changed")
	}
	return nil
}
func tableExistsOath567(ctx context.Context, tx *sql.Tx, name string) (bool, error) {
	var ok bool
	e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)", name).Scan(&ok)
	return ok, e
}

// Precisely these three PVF materials are ordinary stacks, not an account
// pseudo-wallet. The old OathUpgradeService excludes account-vault gold,
// but can consume correctly owned vault materials after bag stacks.
func spendOath567(ctx context.Context, tx *sql.Tx, role int64, account string, id, amount uint32) error {
	if id == 0 {
		r, e := tx.ExecContext(ctx, `UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?`, amount, role, amount)
		if e != nil {
			return e
		}
		if n, e := r.RowsAffected(); e != nil || n != 1 {
			return fmt.Errorf("oath role gold insufficient")
		}
		return nil
	}
	if id != 10401346 && id != 10421371 && id != 10424498 {
		return fmt.Errorf("oath payment template unsupported")
	}
	type stack struct {
		slot uint16
		q    uint32
		raw  []byte
	}
	left := amount
	for _, table := range []string{"stackable_items", "vault_stackables"} {
		if left == 0 {
			break
		}
		var minSlot, maxSlot uint16
		if table == "stackable_items" {
			minSlot, maxSlot, _ = catalog.StackableSlotRange("[material]")
		} else {
			exists, e := tableExistsOath567(ctx, tx, "character_vaults")
			if e != nil {
				return e
			}
			if !exists {
				continue
			}
			var capacity uint16
			e = tx.QueryRowContext(ctx, "SELECT slots FROM character_vaults WHERE character_id=?", role).Scan(&capacity)
			if e == sql.ErrNoRows {
				continue
			}
			if e != nil {
				return e
			}
			if capacity == 0 {
				continue
			}
			maxSlot = capacity - 1
		}
		rows, e := tx.QueryContext(ctx, "SELECT slot,quantity FROM "+table+" WHERE character_id=? AND template=? AND slot BETWEEN ? AND ? AND quantity>0 ORDER BY slot", role, id, minSlot, maxSlot)
		if e != nil {
			return e
		}
		var list []stack
		for rows.Next() {
			var v stack
			if e = rows.Scan(&v.slot, &v.q); e != nil {
				rows.Close()
				return e
			}
			list = append(list, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range list {
			if left == 0 {
				break
			}
			take := min(left, v.q)
			// Preserve native raw carried-over vault stack rows when present.
			// Parent account-vault owner keeps them for later movement packets.
			meta, e := tableExistsOath567(ctx, tx, "account_vault_stack_state")
			if e != nil {
				return e
			}
			space := byte(0)
			if table == "vault_stackables" {
				space = 2
			}
			if meta {
				var raw []byte
				e = tx.QueryRowContext(ctx, "SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=? AND slot=? AND template=?", role, space, v.slot, id).Scan(&raw)
				if e != nil && e != sql.ErrNoRows {
					return e
				}
				if e == nil {
					if len(raw) != 212 || binary.LittleEndian.Uint32(raw[2:]) != id || binary.LittleEndian.Uint32(raw[6:]) != v.q {
						return fmt.Errorf("oath raw owned stack mismatch")
					}
					if take == v.q {
						_, e = tx.ExecContext(ctx, "DELETE FROM account_vault_stack_state WHERE character_id=? AND space=? AND slot=? AND template=?", role, space, v.slot, id)
					} else {
						binary.LittleEndian.PutUint32(raw[6:], v.q-take)
						_, e = tx.ExecContext(ctx, "UPDATE account_vault_stack_state SET state=? WHERE character_id=? AND space=? AND slot=? AND template=?", raw, role, space, v.slot, id)
					}
					if e != nil {
						return e
					}
				}
			}
			var r sql.Result
			if take == v.q {
				r, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE character_id=? AND slot=? AND template=? AND quantity=?", role, v.slot, id, v.q)
			} else {
				r, e = tx.ExecContext(ctx, "UPDATE "+table+" SET quantity=quantity-? WHERE character_id=? AND slot=? AND template=? AND quantity=?", take, role, v.slot, id, v.q)
			}
			if e != nil {
				return e
			}
			if n, e := r.RowsAffected(); e != nil || n != 1 {
				return fmt.Errorf("oath owned stack changed")
			}
			left -= take
		}
	}
	if left > 0 {
		exists, e := tableExistsOath567(ctx, tx, "account_vaults")
		if e != nil {
			return e
		}
		if exists {
			var capacity uint16
			e = tx.QueryRowContext(ctx, "SELECT slots FROM account_vaults WHERE account=?", account).Scan(&capacity)
			if e != nil && e != sql.ErrNoRows {
				return e
			}
			if e == nil && capacity > 0 {
				rows, e := tx.QueryContext(ctx, `SELECT slot,quantity,state FROM account_vault_items WHERE account=? AND template=? AND item_id=0 AND quantity>0 AND slot>=0 AND slot<? ORDER BY slot`, account, id, capacity)
				if e != nil {
					return e
				}
				var list []stack
				for rows.Next() {
					var v stack
					if e = rows.Scan(&v.slot, &v.q, &v.raw); e != nil {
						rows.Close()
						return e
					}
					if len(v.raw) != 212 || binary.LittleEndian.Uint32(v.raw[2:]) != id || binary.LittleEndian.Uint32(v.raw[6:]) != v.q {
						rows.Close()
						return fmt.Errorf("oath shared vault row invalid")
					}
					list = append(list, v)
				}
				e = rows.Err()
				rows.Close()
				if e != nil {
					return e
				}
				for _, v := range list {
					if left == 0 {
						break
					}
					take := min(left, v.q)
					var r sql.Result
					if take == v.q {
						r, e = tx.ExecContext(ctx, "DELETE FROM account_vault_items WHERE account=? AND slot=? AND template=? AND quantity=? AND item_id=0 AND state=?", account, v.slot, id, v.q, v.raw)
					} else {
						after := append([]byte(nil), v.raw...)
						binary.LittleEndian.PutUint32(after[6:], v.q-take)
						r, e = tx.ExecContext(ctx, "UPDATE account_vault_items SET quantity=quantity-?,state=? WHERE account=? AND slot=? AND template=? AND quantity=? AND item_id=0 AND state=?", take, after, account, v.slot, id, v.q, v.raw)
					}
					if e != nil {
						return e
					}
					if n, e := r.RowsAffected(); e != nil || n != 1 {
						return fmt.Errorf("oath shared vault stack changed")
					}
					left -= take
				}
			}
		}
	}
	if left != 0 {
		return fmt.Errorf("oath material %d insufficient %d", id, left)
	}
	return nil
}

// Upgrade commits costs, source-bound tier and the exact request receipt in a
// single transaction. A stale tier/other payment-group retry cannot charge.
func (s *Store) UpgradeOathReinforce567(ctx context.Context, role int64, level, group byte, rules *catalog.OathReinforceRules567, groups *catalog.OathSelections) (OathReinforceState567, bool, error) {
	var zero OathReinforceState567
	price, ok := rules.Price(level, group)
	if !ok {
		return zero, false, fmt.Errorf("oath price unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return zero, false, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, oathUpgradeReceipts567); e != nil {
		return zero, false, e
	}
	if _, e = tx.ExecContext(ctx, oathReinforceSchema567); e != nil {
		return zero, false, e
	}
	acct, e := oathEquipped567(ctx, tx, role, groups)
	if e != nil {
		return zero, false, e
	}
	old, e := readOathReinforce567(ctx, tx, role)
	if e != nil || !rules.Allows(old.Level, old.Choices[:]) {
		return zero, false, fmt.Errorf("oath reinforcement state invalid")
	}
	identity := make([]byte, 16)
	identity[0] = level
	identity[1] = group
	digest := sha256.Sum256(identity)
	var prev, reply []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM oath_upgrade_receipts567 WHERE character_id=? AND level=? AND source=?", role, level, catalog.LateQuestResourceSource).Scan(&prev, &reply)
	if e == nil {
		if !bytes.Equal(prev, digest[:]) || len(reply) != 16 || reply[0] != 1 || reply[1] != level || old.Level < uint32(level) {
			return zero, false, fmt.Errorf("conflicting oath upgrade retry")
		}
		return old, true, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return zero, false, e
	}
	if old.Level+1 != uint32(level) {
		return zero, false, fmt.Errorf("stale or capped oath tier")
	}
	if e = spendOath567(ctx, tx, role, acct, price.Currency, price.Amount); e != nil {
		return zero, false, e
	}
	if e = spendOath567(ctx, tx, role, acct, price.Material, price.Count); e != nil {
		return zero, false, e
	}
	next := old
	next.Level = uint32(level)
	next.Choices[level-1] = 0
	if e = persistOathReinforce567(ctx, tx, role, old, next); e != nil {
		return zero, false, e
	}
	reply = make([]byte, 16)
	reply[0] = 1
	reply[1] = level
	if _, e = tx.ExecContext(ctx, "INSERT INTO oath_upgrade_receipts567 VALUES(?,?,?,?,?)", role, level, catalog.LateQuestResourceSource, digest[:], reply); e != nil {
		return zero, false, e
	}
	return next, false, tx.Commit()
}
func (s *Store) ChangeOathOption567(ctx context.Context, role int64, tier, option byte, rules *catalog.OathReinforceRules567, groups *catalog.OathSelections) (OathReinforceState567, error) {
	var zero OathReinforceState567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	if _, e = oathEquipped567(ctx, tx, role, groups); e != nil {
		return zero, e
	}
	old, e := readOathReinforce567(ctx, tx, role)
	if e != nil || tier < 1 || uint32(tier) > old.Level || option >= 3 || !rules.Allows(old.Level, old.Choices[:]) {
		return zero, fmt.Errorf("unavailable oath option")
	}
	next := old
	next.Choices[tier-1] = option
	if !rules.Allows(next.Level, next.Choices[:]) {
		return zero, fmt.Errorf("invalid oath option")
	}
	if old != next {
		if e = persistOathReinforce567(ctx, tx, role, old, next); e != nil {
			return zero, e
		}
	}
	return next, tx.Commit()
}

func (s *Store) OathReinforceFame567(ctx context.Context, role int64, level byte, rules *catalog.OathReinforceRules567) (uint32, error) {
	if level < 115 || !rules.Valid() {
		return 0, nil
	}
	state, e := s.ReadOathReinforce567(ctx, role)
	if e != nil {
		return 0, e
	}
	return rules.Fame(state.Level), nil
}
