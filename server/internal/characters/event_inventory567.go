package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"math"
)

const EventAccountInventorySpace567 byte = 44
const eventInventorySchema567 = `CREATE TABLE IF NOT EXISTS event_inventory_owner567(account TEXT PRIMARY KEY,legacy_account INTEGER NOT NULL,revision INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS event_inventory_items567(account TEXT NOT NULL,slot INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 63),template INTEGER NOT NULL,count INTEGER NOT NULL CHECK(count BETWEEN 1 AND 2147483647),state BLOB NOT NULL CHECK(length(state) IN(0,212)),PRIMARY KEY(account,slot));
CREATE TABLE IF NOT EXISTS event_exchange_receipt567(account TEXT NOT NULL,role INTEGER NOT NULL,request_key TEXT NOT NULL,payload BLOB NOT NULL,result BLOB NOT NULL,gold INTEGER NOT NULL,PRIMARY KEY(account,role,request_key));`

func eventInventoryAccount567(ctx context.Context, tx *sql.Tx, role int64) (string, bool, error) {
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='event_inventory_owner567')").Scan(&exists); e != nil || !exists {
		return "", false, e
	}
	var account string
	e := tx.QueryRowContext(ctx, "SELECT c.account FROM characters c JOIN event_inventory_owner567 o ON o.account=c.account WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%'", role).Scan(&account)
	if e == sql.ErrNoRows {
		return "", false, nil
	}
	return account, e == nil, e
}

func eventInventoryChange567(ctx context.Context, tx *sql.Tx, account string, template uint32, delta int64) (Item, error) {
	var out Item
	if !catalog.EventAccountStack567(template) || delta == 0 {
		return out, fmt.Errorf("invalid event currency delta")
	}
	// Native space44 is a sequential pseudo-bag. For these two currencies there
	// is at most one row; don't normalize unrelated historical item instances.
	var slot uint16
	var count uint32
	var state []byte
	e := tx.QueryRowContext(ctx, "SELECT slot,count,state FROM event_inventory_items567 WHERE account=? AND template=?", account, template).Scan(&slot, &count, &state)
	found := e == nil
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	if found {
		var n int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM event_inventory_items567 WHERE account=? AND template=?", account, template).Scan(&n); e != nil || n != 1 {
			return out, fmt.Errorf("ambiguous event currency rows: %v", e)
		}
	}
	next := int64(count) + delta
	if next < 0 {
		return out, &MissingMaterialError{Template: template, Have: uint64(count), Need: uint64(-delta)}
	}
	if next > math.MaxInt32 || next > int64(catalog.EffectiveStackLimit(0)) {
		return out, fmt.Errorf("event currency exceeds source effective stack limit")
	}
	if !found {
		var used [64]bool
		rows, e := tx.QueryContext(ctx, "SELECT slot FROM event_inventory_items567 WHERE account=?", account)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var n int
			if e = rows.Scan(&n); e != nil || n < 0 || n >= 64 {
				rows.Close()
				return out, fmt.Errorf("invalid event inventory slot")
			}
			used[n] = true
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
		free := false
		for i, v := range used {
			if !v {
				slot = uint16(i)
				free = true
				break
			}
		}
		if !free {
			return out, fmt.Errorf("event inventory full")
		}
	}
	if len(state) == 212 {
		state = append([]byte(nil), state...)
		binary.LittleEndian.PutUint32(state[6:10], uint32(next))
	}
	if next == 0 {
		_, e = tx.ExecContext(ctx, "DELETE FROM event_inventory_items567 WHERE account=? AND slot=?", account, slot)
	} else {
		if state == nil {
			state = []byte{}
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO event_inventory_items567 VALUES(?,?,?,?,?) ON CONFLICT(account,slot) DO UPDATE SET count=excluded.count,state=excluded.state", account, slot, template, next, state)
	}
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE event_inventory_owner567 SET revision=revision+1 WHERE account=?", account); e != nil {
		return out, e
	}
	return Item{Space: EventAccountInventorySpace567, Slot: slot, Template: template, Quantity: uint32(next), State: state}, nil
}

// Owners are resolved from the migrated role-to-original-account mapping, not
// from a client supplied account. Import immutable raw rows only once.
func eventInventoryPrepare567(ctx context.Context, tx *sql.Tx, role int64, normalize bool) (string, error) {
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return "", e
	}
	if _, e = tx.ExecContext(ctx, eventInventorySchema567); e != nil {
		return "", e
	}
	var known bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM event_inventory_owner567 WHERE account=?)", account).Scan(&known); e != nil {
		return "", e
	}
	if !known {
		old, e := legacyAccountOwner(ctx, tx, account)
		if e != nil {
			return "", e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO event_inventory_owner567 VALUES(?,?,0)", account, old); e != nil {
			return "", e
		}
		var exists bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_account_inventory_item')").Scan(&exists); e != nil {
			return "", e
		}
		if old > 0 && exists {
			type saved struct {
				slot     uint16
				template uint32
				state    []byte
			}
			var list []saved
			rows, e := tx.QueryContext(ctx, "SELECT slot,item_id,state FROM legacy_account_inventory_item WHERE account_id=? AND length(sockets)=0 AND length(auxiliary)=0 AND length(fusion)=0 ORDER BY slot", old)
			if e != nil {
				return "", e
			}
			for rows.Next() {
				var x saved
				if e = rows.Scan(&x.slot, &x.template, &x.state); e != nil {
					rows.Close()
					return "", e
				}
				if x.slot >= 64 || x.template <= 1 || len(x.state) != 212 || binary.LittleEndian.Uint16(x.state) != x.slot || binary.LittleEndian.Uint32(x.state[2:]) != x.template || binary.LittleEndian.Uint32(x.state[6:]) == 0 || binary.LittleEndian.Uint32(x.state[6:]) > math.MaxInt32 {
					rows.Close()
					return "", fmt.Errorf("invalid legacy space44 item")
				}
				list = append(list, x)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return "", e
			}
			var n int
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM legacy_account_inventory_item WHERE account_id=?", old).Scan(&n); e != nil || n != len(list) {
				return "", fmt.Errorf("legacy space44 has unsupported extension; preserved without mutation")
			}
			for _, x := range list {
				if _, e = tx.ExecContext(ctx, "INSERT INTO event_inventory_items567 VALUES(?,?,?,?,?)", account, x.slot, x.template, binary.LittleEndian.Uint32(x.state[6:]), x.state); e != nil {
					return "", e
				}
			}
		}
	}
	if normalize {
		// V7 previously delivered these exact account items into regular bags.
		// Normalize actual current stacks from every owned character once as a
		// debit/credit; do not copy amounts again from historical receipt tables.
		for _, template := range []uint32{catalog.DestinyExchangeCoin567, catalog.PrimevalExchangeCoin567} {
			var n int64
			if e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(i.quantity),0) FROM stackable_items i JOIN characters c ON c.id=i.character_id WHERE c.account=? AND i.template=?", account, template).Scan(&n); e != nil {
				return "", e
			}
			if n <= 0 {
				continue
			}
			if _, e = eventInventoryChange567(ctx, tx, account, template, n); e != nil {
				return "", e
			}
			if _, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE template=? AND character_id IN(SELECT id FROM characters WHERE account=?)", template, account); e != nil {
				return "", e
			}
		}
	}
	return account, nil
}

func (s *Store) PrepareEventAccountInventory567(ctx context.Context, role int64) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = eventInventoryPrepare567(ctx, tx, role, true); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) EventAccountInventory567(ctx context.Context, role int64) ([]Item, int64, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, 0, e
	}
	defer tx.Rollback()
	account, active, e := eventInventoryAccount567(ctx, tx, role)
	if e != nil || !active {
		return nil, 0, e
	}
	var revision int64
	if e = tx.QueryRowContext(ctx, "SELECT revision FROM event_inventory_owner567 WHERE account=?", account).Scan(&revision); e != nil {
		return nil, 0, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT slot,template,count,state FROM event_inventory_items567 WHERE account=? ORDER BY slot", account)
	if e != nil {
		return nil, 0, e
	}
	var list []Item
	for rows.Next() {
		x := Item{Space: EventAccountInventorySpace567}
		if e = rows.Scan(&x.Slot, &x.Template, &x.Quantity, &x.State); e != nil {
			rows.Close()
			return nil, 0, e
		}
		list = append(list, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, 0, e
	}
	return list, revision, tx.Commit()
}

// All mail, normal pickups and quest stack grants already share these native
// placement functions. Route only source-verified currency to space44, and
// only once this owner is explicitly enabled.
func eventCurrencyDelta567(ctx context.Context, tx *sql.Tx, role int64, template uint32, delta int64) (Item, bool, error) {
	if !catalog.EventAccountStack567(template) {
		return Item{}, false, nil
	}
	account, active, e := eventInventoryAccount567(ctx, tx, role)
	if e != nil || !active {
		return Item{}, active, e
	}
	row, e := eventInventoryChange567(ctx, tx, account, template, delta)
	return row, true, e
}

func (s *Store) EventInventoryConfigured567(ctx context.Context) (bool, error) {
	var exists bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='event_inventory_owner567')").Scan(&exists); e != nil || !exists {
		return false, e
	}
	var found bool
	e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM event_inventory_owner567)").Scan(&found)
	return found, e
}
