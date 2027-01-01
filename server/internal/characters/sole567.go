package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"sort"
	"time"
)

type SoleRule567 struct {
	Maximum         byte
	Quality, Create map[int32]map[uint32]uint32
	Options         map[uint16]bool
	Fame            []uint32
	Durability      uint16
}
type SoleRequest567 struct {
	Op       uint16
	Space    byte
	Slot     uint16
	Template uint32
	Group    int32
	Option   uint16
}

func ParseSole567(op uint16, b []byte) (SoleRequest567, error) {
	r := SoleRequest567{Op: op}
	if len(b) != 16 {
		return r, fmt.Errorf("sole request length")
	}
	switch op {
	case 2289:
		r.Space = b[1]
		r.Slot = binary.LittleEndian.Uint16(b[2:])
		r.Group = int32(binary.LittleEndian.Uint32(b[4:]))
	case 2290:
		r.Template = binary.LittleEndian.Uint32(b[1:])
		r.Group = int32(binary.LittleEndian.Uint32(b[5:]))
	case 81:
		r.Space = b[6]
		r.Slot = binary.LittleEndian.Uint16(b)
		r.Template = binary.LittleEndian.Uint32(b[2:])
		r.Group = int32(binary.LittleEndian.Uint32(b[11:]))
		if !soleResealable567(r.Template) || binary.LittleEndian.Uint16(b[7:]) != 0 || r.Group < 0 || r.Group > 1 || b[15] != 0 {
			return r, fmt.Errorf("not sole reseal request")
		}
	case 2475:
		if b[0] != 0 {
			return r, fmt.Errorf("sole option action")
		}
		r.Space = b[1]
		r.Slot = binary.LittleEndian.Uint16(b[2:])
		r.Template = binary.LittleEndian.Uint32(b[6:])
		r.Option = binary.LittleEndian.Uint16(b[10:])
		if r.Template == 0 || r.Option == 0 {
			return r, fmt.Errorf("sole option identity")
		}
	default:
		return r, fmt.Errorf("unsupported sole operation")
	}
	if op != 2290 && (r.Space != 0 && r.Space != 3 || r.Slot > 32767) || r.Group < 0 {
		return r, fmt.Errorf("sole address/group")
	}
	return r, nil
}
func (s *Store) ChangeSole567(ctx context.Context, role int64, key string, body []byte, req SoleRequest567, rules map[uint32]SoleRule567, gain byte, useVault bool) ([]byte, error) {
	if role <= 0 || key == "" || len(body) != 16 {
		return nil, fmt.Errorf("invalid sole identity")
	}
	parsed, parseErr := ParseSole567(req.Op, body)
	if parseErr != nil || parsed != req {
		return nil, fmt.Errorf("sole request mismatch")
	}
	hash := sha256.Sum256(body)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var oldHash, response []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&oldHash, &response)
	if e == nil {
		if !bytes.Equal(oldHash, hash[:]) {
			return nil, fmt.Errorf("sole replay mismatch")
		}
		return response, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return nil, e
	}
	var target Item
	var state []byte
	if req.Op != 2290 {
		e = tx.QueryRowContext(ctx, "SELECT i.id,i.template,i.durability,g.state FROM items i LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id WHERE i.character_id=? AND i.space=? AND i.slot=?", role, req.Space, req.Slot).Scan(&target.ID, &target.Template, &target.Durability, &state)
		if e != nil {
			return nil, e
		}
		if req.Template != 0 && target.Template != req.Template {
			return nil, fmt.Errorf("sole target mismatch")
		}
		req.Template = target.Template
		if len(state) == 0 {
			state = make([]byte, 212)
			binary.LittleEndian.PutUint16(state, req.Slot)
			binary.LittleEndian.PutUint32(state[2:], target.Template)
			binary.LittleEndian.PutUint16(state[11:], target.Durability)
		}
		if len(state) != 212 || binary.LittleEndian.Uint32(state[2:]) != target.Template {
			return nil, fmt.Errorf("sole raw identity")
		}
	}
	rule, ok := rules[req.Template]
	if !ok {
		return nil, fmt.Errorf("not PVF sole equipment")
	}
	var costs map[uint32]uint32
	switch req.Op {
	case 2289:
		if state[203] >= rule.Maximum || gain < 5 || gain > 20 {
			return nil, fmt.Errorf("invalid sole precision")
		}
		costs = rule.Quality[req.Group]
		state[203] = byte(min(int(rule.Maximum), int(state[203])+int(gain)))
	case 2290:
		costs = rule.Create[req.Group]
	case 81:
		if !soleResealable567(req.Template) || req.Group < 0 || req.Group > 1 || state[13] != 0 || state[10]>>5 >= 4 {
			return nil, fmt.Errorf("invalid sole reseal")
		}
		material := uint32(10404807)
		if req.Template == 100391142 {
			material = 10407241
		}
		costs = map[uint32]uint32{material: 200, 10404719: 500, 10361516: 1}
		if req.Group == 0 {
			costs[10401346] = 10000
		} else {
			costs[0] = 50000000
		}
		state[10] = (state[10] & 31) | ((state[10]>>5 + 1) << 5)
		state[13] = 1
	case 2475:
		if state[203] != rule.Maximum || !rule.Options[req.Option] {
			return nil, fmt.Errorf("invalid sole option")
		}
		binary.LittleEndian.PutUint16(state[154:], req.Option)
	default:
		return nil, fmt.Errorf("unsupported sole operation")
	}
	if req.Op != 2475 && len(costs) == 0 {
		return nil, fmt.Errorf("invalid PVF sole payment")
	}
	if e = spendUpgradeCosts567(ctx, tx, role, costs, useVault); e != nil {
		return nil, e
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if req.Op == 2290 {
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return nil, e
		}
		target, e = placeEquipment(ctx, tx, role, req.Template, rule.Durability, fmt.Sprintf("sole:%d:%s", role, key), used)
		if e != nil {
			return nil, e
		}
		state = make([]byte, 212)
		binary.LittleEndian.PutUint16(state, target.Slot)
		binary.LittleEndian.PutUint32(state[2:], target.Template)
		binary.LittleEndian.PutUint16(state[11:], target.Durability)
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?) ON CONFLICT(item_id) DO UPDATE SET state=excluded.state,updated_at=excluded.updated_at WHERE item_growth.character_id=excluded.character_id", target.ID, role, state, now); e != nil {
		return nil, e
	}
	response = make([]byte, 8)
	response[0] = 1
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", role, key, hash[:], response, now); e != nil {
		return nil, e
	}
	return response, tx.Commit()
}

// Reseal scope matches the older accepted command exactly; ring/support are excluded.
func soleResealable567(item uint32) bool { return item == 100354181 || item == 100391142 }

// Preserve every state field except the known seal byte on actual worn transfer.
func unsealWornSole567(ctx context.Context, tx *sql.Tx, role int64, item Item) error {
	if item.Space != 3 || !soleResealable567(item.Template) {
		return nil
	}
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT state FROM item_growth WHERE item_id=? AND character_id=?", item.ID, role).Scan(&raw)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	if len(raw) != 212 || binary.LittleEndian.Uint32(raw[2:]) != item.Template {
		return fmt.Errorf("sole wear identity mismatch")
	}
	if raw[13] != 1 {
		return nil
	}
	raw[13] = 0
	_, e = tx.ExecContext(ctx, "UPDATE item_growth SET state=?,updated_at=? WHERE item_id=? AND character_id=?", raw, time.Now().UTC().Format(time.RFC3339Nano), item.ID, role)
	return e
}

// Only native, already initialized shared vault rows are eligible. This never debits
// the immutable legacy snapshot or runs a second transaction.
type soleVault567 struct {
	account string
	slots   uint16
	gold    uint32
}

func soleVaultOwner567(ctx context.Context, tx *sql.Tx, role int64) (soleVault567, error) {
	var v soleVault567
	var exists bool
	e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='account_vaults') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='account_vault_items')").Scan(&exists)
	if e != nil || !exists {
		return v, e
	}
	e = tx.QueryRowContext(ctx, "SELECT v.account,v.slots,v.gold FROM account_vaults v JOIN characters c ON c.account=v.account WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%' AND v.slots>0", role).Scan(&v.account, &v.slots, &v.gold)
	if e == sql.ErrNoRows {
		return soleVault567{}, nil
	}
	return v, e
}
func spendSoleShared567(ctx context.Context, tx *sql.Tx, v soleVault567, id, left uint32) (uint32, error) {
	rows, e := tx.QueryContext(ctx, "SELECT slot,quantity,state FROM account_vault_items WHERE account=? AND template=? AND quantity>0 AND item_id=0 AND slot>=0 AND slot<? ORDER BY slot", v.account, id, v.slots)
	if e != nil {
		return left, e
	}
	type stack struct {
		slot  uint16
		q     uint32
		state []byte
	}
	var stacks []stack
	for rows.Next() {
		var x stack
		if e = rows.Scan(&x.slot, &x.q, &x.state); e != nil {
			rows.Close()
			return left, e
		}
		stacks = append(stacks, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return left, e
	}
	for _, x := range stacks {
		if left == 0 {
			break
		}
		if len(x.state) != 212 || binary.LittleEndian.Uint32(x.state[2:]) != id || binary.LittleEndian.Uint32(x.state[6:]) != x.q {
			return left, fmt.Errorf("sole shared material identity")
		}
		take := min(left, x.q)
		var r sql.Result
		if take == x.q {
			r, e = tx.ExecContext(ctx, "DELETE FROM account_vault_items WHERE account=? AND slot=? AND template=? AND quantity=? AND state=?", v.account, x.slot, id, x.q, x.state)
		} else {
			after := append([]byte(nil), x.state...)
			binary.LittleEndian.PutUint32(after[6:], x.q-take)
			r, e = tx.ExecContext(ctx, "UPDATE account_vault_items SET quantity=?,state=? WHERE account=? AND slot=? AND template=? AND quantity=? AND state=?", x.q-take, after, v.account, x.slot, id, x.q, x.state)
		}
		if e != nil {
			return left, e
		}
		if n, e := r.RowsAffected(); e != nil || n != 1 {
			return left, fmt.Errorf("sole shared material changed")
		}
		left -= take
	}
	return left, nil
}

func spendUpgradeCosts567(ctx context.Context, tx *sql.Tx, role int64, costs map[uint32]uint32, useVault bool) error {
	var e error
	ids := make([]uint32, 0, len(costs))
	for id, q := range costs {
		if q == 0 {
			return fmt.Errorf("empty sole payment")
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var vault soleVault567
	if useVault && len(costs) > 0 {
		vault, e = soleVaultOwner567(ctx, tx, role)
		if e != nil {
			return e
		}
	}
	for _, id := range ids {
		left := costs[id]
		if id == 0 {
			if vault.account != "" && vault.gold > 0 {
				take := min(left, vault.gold)
				res, e := tx.ExecContext(ctx, "UPDATE account_vaults SET gold=gold-? WHERE account=? AND gold=? AND slots=?", take, vault.account, vault.gold, vault.slots)
				if e != nil {
					return e
				}
				if n, e := res.RowsAffected(); e != nil || n != 1 {
					return fmt.Errorf("sole shared gold changed")
				}
				left -= take
			}
			if left == 0 {
				continue
			}
			r, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", left, role, left)
			if e != nil {
				return e
			}
			if n, e := r.RowsAffected(); e != nil || n != 1 {
				return fmt.Errorf("sole gold shortage")
			}
			continue
		}
		tables := []string{"stackable_items"}
		if useVault {
			tables = append(tables, "vault_stackables")
		}
		for _, table := range tables {
			rows, e := tx.QueryContext(ctx, "SELECT slot,quantity FROM "+table+" WHERE character_id=? AND template=? AND quantity>0 ORDER BY slot", role, id)
			if e != nil {
				return e
			}
			type stack struct {
				slot uint16
				q    uint32
			}
			var stacks []stack
			for rows.Next() {
				var x stack
				if e = rows.Scan(&x.slot, &x.q); e != nil {
					rows.Close()
					return e
				}
				stacks = append(stacks, x)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
			for _, x := range stacks {
				if left == 0 {
					break
				}
				take := min(left, x.q)
				left -= take
				var result sql.Result
				if take == x.q {
					result, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE character_id=? AND slot=? AND template=? AND quantity=?", role, x.slot, id, x.q)
				} else {
					result, e = tx.ExecContext(ctx, "UPDATE "+table+" SET quantity=quantity-? WHERE character_id=? AND slot=? AND template=? AND quantity=?", take, role, x.slot, id, x.q)
				}
				if e != nil {
					return e
				}
				if n, e := result.RowsAffected(); e != nil || n != 1 {
					return fmt.Errorf("sole material changed")
				}
			}
			if left == 0 {
				break
			}
		}
		if left > 0 && vault.account != "" {
			left, e = spendSoleShared567(ctx, tx, vault, id, left)
			if e != nil {
				return e
			}
		}
		if left != 0 {
			return fmt.Errorf("sole material %d shortage %d", id, left)
		}
	}

	return nil
}
