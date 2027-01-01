package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
)

const accountCommonSchema567 = `CREATE TABLE IF NOT EXISTS account_common_567(account TEXT NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL CHECK(quantity>0),raw BLOB NOT NULL CHECK(length(raw)=212),PRIMARY KEY(account,slot),UNIQUE(account,template));CREATE TABLE IF NOT EXISTS account_common_init567(account TEXT PRIMARY KEY);`

func commonItem45(def catalog.Item) bool {
	for _, c := range def.Source.Cells {
		if c.Type == 3 && c.Text == "[stack in account common item inventory]" {
			return true
		}
	}
	return false
}
func (s *Store) RestoreAccountCommon567(ctx context.Context, role int64, lookup func(uint32) (catalog.Item, bool)) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, accountCommonSchema567); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_common_init567 WHERE account=?)", a).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return tx.Commit()
	}
	old, e := legacyAccountOwner(ctx, tx, a)
	if e != nil {
		return e
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_common_item')").Scan(&exists); e != nil {
		return e
	}
	if old != 0 && exists {
		rows, e := tx.QueryContext(ctx, "SELECT item_id,slot,state,sockets,auxiliary,fusion FROM legacy_account_common_item WHERE account_id=?", old)
		if e != nil {
			return e
		}
		type row struct {
			id   uint32
			slot uint16
			b    []byte
		}
		var pending []row
		for rows.Next() {
			var v row
			var sockets, aux, fusion []byte
			if e = rows.Scan(&v.id, &v.slot, &v.b, &sockets, &aux, &fusion); e != nil {
				rows.Close()
				return e
			}
			def, ok := lookup(v.id)
			if !ok || !commonItem45(def) || v.slot >= 50 || len(v.b) != 212 || len(sockets)+len(aux)+len(fusion) != 0 || binary.LittleEndian.Uint32(v.b[2:]) != v.id || binary.LittleEndian.Uint32(v.b[6:]) == 0 {
				rows.Close()
				return fmt.Errorf("unsupported account common snapshot")
			}
			pending = append(pending, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range pending {
			if _, e = tx.ExecContext(ctx, "INSERT INTO account_common_567 VALUES(?,?,?,?,?)", a, v.slot, v.id, binary.LittleEndian.Uint32(v.b[6:]), v.b); e != nil {
				return e
			}
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO account_common_init567 VALUES(?)", a); e != nil {
		return e
	}
	return tx.Commit()
}
func creditAccountCommon567(ctx context.Context, tx *sql.Tx, role int64, id, count, limit uint32) error {
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return e
	}
	var slot uint16
	var q uint32
	var raw []byte
	e = tx.QueryRowContext(ctx, "SELECT slot,quantity,raw FROM account_common_567 WHERE account=? AND template=?", a, id).Scan(&slot, &q, &raw)
	if e == sql.ErrNoRows {
		for slot = 0; slot < 50; slot++ {
			var exists bool
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_common_567 WHERE account=? AND slot=?)", a, slot).Scan(&exists); e != nil {
				return e
			}
			if !exists {
				break
			}
		}
		if slot == 50 {
			return fmt.Errorf("account common inventory full")
		}
		raw = make([]byte, 212)
		binary.LittleEndian.PutUint16(raw, slot)
		binary.LittleEndian.PutUint32(raw[2:], id)
	} else if e != nil {
		return e
	}
	if len(raw) != 212 || q > limit || count > limit-q {
		return fmt.Errorf("account common stack full")
	}
	q += count
	binary.LittleEndian.PutUint32(raw[6:], q)
	_, e = tx.ExecContext(ctx, "INSERT INTO account_common_567 VALUES(?,?,?,?,?) ON CONFLICT(account,slot) DO UPDATE SET quantity=excluded.quantity,raw=excluded.raw", a, slot, id, q, raw)
	return e
}
func debitEmblemWorkshopMaterial(ctx context.Context, tx *sql.Tx, role int64, x EmblemWorkshopSource, lookup func(uint32) (catalog.Item, bool)) error {
	def, ok := lookup(x.Item)
	if !ok {
		return fmt.Errorf("material missing")
	}
	if !commonItem45(def) {
		return emblemWorkshopDebit(ctx, tx, role, x)
	}
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return e
	}
	var q uint32
	var raw []byte
	if e = tx.QueryRowContext(ctx, "SELECT quantity,raw FROM account_common_567 WHERE account=? AND template=? AND slot=?", a, x.Item, x.Slot).Scan(&q, &raw); e != nil || len(raw) != 212 || q < x.Count {
		return fmt.Errorf("account common material insufficient")
	}
	q -= x.Count
	if q == 0 {
		_, e = tx.ExecContext(ctx, "DELETE FROM account_common_567 WHERE account=? AND slot=? AND template=?", a, x.Slot, x.Item)
	} else {
		binary.LittleEndian.PutUint32(raw[6:], q)
		_, e = tx.ExecContext(ctx, "UPDATE account_common_567 SET quantity=?,raw=? WHERE account=? AND slot=? AND template=?", q, raw, a, x.Slot, x.Item)
	}
	return e
}

func (s *Store) AccountCommonRows567(ctx context.Context, role int64) ([]Item, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT slot,template,quantity,raw FROM account_common_567 WHERE account=? ORDER BY slot", a)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		v := Item{Space: 45}
		if e = rows.Scan(&v.Slot, &v.Template, &v.Quantity, &v.State); e != nil {
			return nil, e
		}
		if v.Slot >= 50 || len(v.State) != 212 || binary.LittleEndian.Uint32(v.State[2:]) != v.Template || binary.LittleEndian.Uint32(v.State[6:]) != v.Quantity {
			return nil, fmt.Errorf("invalid account common state")
		}
		out = append(out, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
