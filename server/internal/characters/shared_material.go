package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"math"
)

const sharedMaterialSchema = `CREATE TABLE IF NOT EXISTS account_material_native(account TEXT NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL CHECK(quantity BETWEEN 0 AND 2147483647),PRIMARY KEY(account,template));
CREATE TABLE IF NOT EXISTS account_material_owner(account TEXT PRIMARY KEY,legacy_account INTEGER NOT NULL,revision INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS account_material_receipt(character_id INTEGER NOT NULL,origin TEXT NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(character_id,origin));
CREATE TABLE IF NOT EXISTS account_material_buy_receipt(account TEXT NOT NULL,character_id INTEGER NOT NULL,origin TEXT NOT NULL,payload BLOB NOT NULL,result TEXT NOT NULL,gold INTEGER NOT NULL,PRIMARY KEY(account,character_id,origin));`

func legacyAccountOwner(ctx context.Context, tx *sql.Tx, account string) (int64, error) {
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_character')").Scan(&exists); e != nil || !exists {
		return 0, e
	}
	var old, n int64
	if e := tx.QueryRowContext(ctx, "SELECT coalesce(min(l.account_id),0),count(DISTINCT l.account_id) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE c.account=?", account).Scan(&old, &n); e != nil {
		return 0, e
	}
	if n > 1 {
		return 0, fmt.Errorf("ambiguous legacy account owner")
	}
	if n == 0 {
		return 0, nil
	}
	var owners int64
	if e := tx.QueryRowContext(ctx, "SELECT count(DISTINCT c.account) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE l.account_id=? AND c.account NOT LIKE 'deleted:%'", old).Scan(&owners); e != nil || owners != 1 {
		return 0, fmt.Errorf("legacy account belongs to multiple owners")
	}
	return old, nil
}
func sharedMaterialAccount(ctx context.Context, tx *sql.Tx, role int64) (string, bool, error) {
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='account_material_owner')").Scan(&exists); e != nil || !exists {
		return "", false, e
	}
	var account string
	e := tx.QueryRowContext(ctx, "SELECT c.account FROM characters c JOIN account_material_owner a ON c.account=a.account WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%'", role).Scan(&account)
	if e == sql.ErrNoRows {
		return "", false, nil
	}
	return account, e == nil, e
}
func sharedMaterialBalance(ctx context.Context, tx *sql.Tx, account string, template uint32) (uint32, error) {
	var q uint32
	e := tx.QueryRowContext(ctx, "SELECT quantity FROM account_material_native WHERE account=? AND template=?", account, template).Scan(&q)
	if e == sql.ErrNoRows {
		return 0, nil
	}
	return q, e
}
func sharedMaterialChange(ctx context.Context, tx *sql.Tx, account string, template uint32, delta int64) (Item, error) {
	slot, ok := catalog.SharedMaterialSlot(template)
	if !ok || delta == 0 {
		return Item{}, fmt.Errorf("invalid native shared amount")
	}
	old, e := sharedMaterialBalance(ctx, tx, account, template)
	if e != nil {
		return Item{}, e
	}
	next := int64(old) + delta
	if next < 0 {
		return Item{}, &MissingMaterialError{Template: template, Have: uint64(old), Need: uint64(-delta)}
	}
	if next > math.MaxInt32 {
		return Item{}, fmt.Errorf("native shared material overflow")
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO account_material_native VALUES(?,?,?) ON CONFLICT(account,template) DO UPDATE SET quantity=excluded.quantity", account, template, next); e != nil {
		return Item{}, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE account_material_owner SET revision=revision+1 WHERE account=?", account); e != nil {
		return Item{}, e
	}
	return Item{Space: catalog.SharedMaterialSpace, Slot: slot, Template: template, Quantity: uint32(next)}, nil
}
func sharedMaterialDelta(ctx context.Context, tx *sql.Tx, role int64, template uint32, delta int64) (Item, bool, error) {
	if _, ok := catalog.SharedMaterialSlot(template); !ok {
		return Item{}, false, nil
	}
	account, active, e := sharedMaterialAccount(ctx, tx, role)
	if e != nil || !active {
		return Item{}, active, e
	}
	row, e := sharedMaterialChange(ctx, tx, account, template, delta)
	return row, true, e
}

// Moving to the native ledger hides all v12 balances for this account in
// carried_stacks_cn. Transfer them in the same transaction as ownership.
// A legacy import can describe the same balance. Never sum two snapshots.
func moveV12SharedMaterials(ctx context.Context, tx *sql.Tx, account string) error {
	rows, err := tx.QueryContext(ctx, `SELECT v.template,v.quantity,n.quantity
		FROM account_materials_cn v LEFT JOIN account_material_native n
		ON n.account=v.account AND n.template=v.template WHERE v.account=?`, account)
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := false
	for rows.Next() {
		var id, qty uint32
		var native sql.NullInt64
		if err := rows.Scan(&id, &qty, &native); err != nil {
			return err
		}
		if _, ok := catalog.SharedMaterialSlot(id); !ok || qty > math.MaxInt32 {
			return fmt.Errorf("unsupported v12 material balance for %d", id)
		}
		if native.Valid && native.Int64 != int64(qty) {
			return fmt.Errorf("conflicting shared material balances for %d, keeping both ledgers unchanged", id)
		}
		seen = true
	}
	if err := rows.Err(); err != nil || !seen {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO account_material_native(account,template,quantity)
		SELECT account,template,quantity FROM account_materials_cn WHERE account=?
		ON CONFLICT(account,template) DO NOTHING`, account); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM account_materials_cn WHERE account=?", account)
	return err
}

// Restore only the one old account ledger, not per-character copies.
// Historical grant keys are imported solely as duplicate receipts. Any new
// native carried stack is normalized once in the same transaction.
func (s *Store) RestoreSharedMaterials(ctx context.Context, role int64, lookup func(uint32) (catalog.Item, bool)) error {
	if e := catalog.ValidateSharedMaterials(lookup); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var account string
	if e = tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&account); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, sharedMaterialSchema); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_material_owner WHERE account=?)", account).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		old, e := legacyAccountOwner(ctx, tx, account)
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO account_material_owner(account,legacy_account) VALUES(?,?)", account, old); e != nil {
			return e
		}
		var has bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_material')").Scan(&has); e != nil {
			return e
		}
		if old != 0 && has {
			rows, e := tx.QueryContext(ctx, "SELECT item_id,count FROM legacy_account_material WHERE account_id=? ORDER BY item_id", old)
			if e != nil {
				return e
			}
			seen := map[uint32]bool{}
			var balances []Item
			for rows.Next() {
				var i Item
				if e = rows.Scan(&i.Template, &i.Quantity); e != nil {
					rows.Close()
					return e
				}
				if _, ok := catalog.SharedMaterialSlot(i.Template); !ok || seen[i.Template] || i.Quantity > math.MaxInt32 {
					rows.Close()
					return fmt.Errorf("invalid legacy shared material")
				}
				seen[i.Template] = true
				balances = append(balances, i)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
			for _, i := range balances {
				if _, e = tx.ExecContext(ctx, "INSERT INTO account_material_native VALUES(?,?,?)", account, i.Template, i.Quantity); e != nil {
					return e
				}
			}
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_material_source')").Scan(&has); e != nil {
				return e
			}
			if has {
				rows, e = tx.QueryContext(ctx, "SELECT l.character_id,l.grant_key,l.item_id FROM legacy_account_material_source l JOIN legacy_character lc ON lc.character_id=l.character_id JOIN characters c ON c.id=l.character_id WHERE lc.account_id=? AND c.account=?", old, account)
				if e != nil {
					return e
				}
				type receipt struct {
					role int64
					key  string
					t    uint32
				}
				var rs []receipt
				for rows.Next() {
					var r receipt
					if e = rows.Scan(&r.role, &r.key, &r.t); e != nil {
						rows.Close()
						return e
					}
					if _, ok := catalog.SharedMaterialSlot(r.t); !ok || r.key == "" {
						rows.Close()
						return fmt.Errorf("invalid legacy material receipt")
					}
					rs = append(rs, r)
				}
				e = rows.Err()
				rows.Close()
				if e != nil {
					return e
				}
				for _, r := range rs {
					if _, e = tx.ExecContext(ctx, "INSERT INTO account_material_receipt(character_id,origin,template) VALUES(?,?,?)", r.role, r.key, r.t); e != nil {
						return e
					}
				}
			}
		}
	}
	if e = moveV12SharedMaterials(ctx, tx, account); e != nil {
		return e
	}
	for _, id := range catalog.SharedMaterialIDs {
		// Current migrated bag did not contain these 17 IDs; future grants left
		// in an ordinary bag are actual new instances, not copies of balances.
		var q int64
		if e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(b.quantity),0) FROM stackable_items b JOIN characters c ON c.id=b.character_id WHERE c.account=? AND b.template=?", account, id).Scan(&q); e != nil {
			return e
		}
		if q > 0 {
			if _, e = sharedMaterialChange(ctx, tx, account, id, q); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE template=? AND character_id IN (SELECT id FROM characters WHERE account=?)", id, account); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}
func sharedMaterialRowsTx(ctx context.Context, tx *sql.Tx, role int64) ([]Item, int64, error) {
	account, active, e := sharedMaterialAccount(ctx, tx, role)
	if e != nil || !active {
		return nil, 0, e
	}
	var revision int64
	if e = tx.QueryRowContext(ctx, "SELECT revision FROM account_material_owner WHERE account=?", account).Scan(&revision); e != nil {
		return nil, 0, e
	}
	var out []Item
	for _, id := range catalog.SharedMaterialIDs {
		q, e := sharedMaterialBalance(ctx, tx, account, id)
		if e != nil {
			return nil, 0, e
		}
		slot, _ := catalog.SharedMaterialSlot(id)
		out = append(out, Item{Space: catalog.SharedMaterialSpace, Slot: slot, Template: id, Quantity: q})
	}
	return out, revision, nil
}
func (s *Store) SharedMaterialRows(ctx context.Context, role int64) ([]Item, int64, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, 0, e
	}
	defer tx.Rollback()
	i, r, e := sharedMaterialRowsTx(ctx, tx, role)
	if e != nil {
		return nil, 0, e
	}
	return i, r, tx.Commit()
}
func (s *Store) SharedMaterialConfigured(ctx context.Context) (bool, error) {
	var exists bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='account_material_owner')").Scan(&exists); e != nil || !exists {
		return false, e
	}
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_material_owner)").Scan(&exists); e != nil {
		return false, e
	}
	return exists, nil
}
func sharedMaterialPickup(ctx context.Context, tx *sql.Tx, role int64, origin string, template, count uint32) ([]Item, bool, error) {
	slot, ok := catalog.SharedMaterialSlot(template)
	if !ok {
		return nil, false, nil
	}
	account, enabled, e := sharedMaterialAccount(ctx, tx, role)
	if e != nil || !enabled {
		return nil, enabled, e
	}
	var old, qty uint32
	e = tx.QueryRowContext(ctx, "SELECT template,quantity FROM account_material_receipt WHERE character_id=? AND origin=?", role, origin).Scan(&old, &qty)
	if e == nil {
		if old != template || qty != 0 && qty != count {
			return nil, true, fmt.Errorf("shared material pickup receipt conflict")
		}
		v, e := sharedMaterialBalance(ctx, tx, account, template)
		return []Item{{Space: 36, Slot: slot, Template: template, Quantity: v}}, true, e
	}
	if e != sql.ErrNoRows {
		return nil, true, e
	}
	// The role may have acquired this material before the account ledger
	// was enabled. Its old pickup receipt survived the one-time normalization.
	e = tx.QueryRowContext(ctx, "SELECT template FROM stackable_pickups WHERE origin=? AND character_id=?", origin, role).Scan(&old)
	if e == nil {
		if old != template {
			return nil, true, fmt.Errorf("historical native pickup receipt conflict")
		}
		v, e := sharedMaterialBalance(ctx, tx, account, template)
		return []Item{{Space: 36, Slot: slot, Template: template, Quantity: v}}, true, e
	}
	if e != sql.ErrNoRows {
		return nil, true, e
	}
	row, e := sharedMaterialChange(ctx, tx, account, template, int64(count))
	if e != nil {
		return nil, true, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO account_material_receipt VALUES(?,?,?,?)", role, origin, template, count); e != nil {
		return nil, true, e
	}
	return []Item{row}, true, nil
}
