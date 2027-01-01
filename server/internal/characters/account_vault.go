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

const AccountVaultSpace byte = 12

type AccountVaultState struct {
	Capacity, LegacyCapacity uint16
	Gold                     uint32
	Items                    []Item
}

const accountVaultSchema = `CREATE TABLE IF NOT EXISTS account_vaults(account TEXT PRIMARY KEY,slots INTEGER NOT NULL,legacy_slots INTEGER NOT NULL,gold INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS account_vault_items(account TEXT NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL,item_id INTEGER NOT NULL DEFAULT 0,state BLOB NOT NULL CHECK(length(state)=212),PRIMARY KEY(account,slot));
CREATE TABLE IF NOT EXISTS account_vault_replay(account TEXT NOT NULL,operation_key TEXT NOT NULL,role INTEGER NOT NULL,hash BLOB NOT NULL,amount INTEGER NOT NULL,PRIMARY KEY(account,operation_key));
CREATE TABLE IF NOT EXISTS account_vault_stack_state(character_id INTEGER NOT NULL,space INTEGER NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,state BLOB NOT NULL CHECK(length(state)=212),PRIMARY KEY(character_id,space,slot));
CREATE TRIGGER IF NOT EXISTS account_vault_stack_removed AFTER DELETE ON stackable_items BEGIN DELETE FROM account_vault_stack_state WHERE character_id=OLD.character_id AND space=0 AND slot=OLD.slot; END;
CREATE TRIGGER IF NOT EXISTS account_vault_stack_replaced AFTER UPDATE OF template ON stackable_items WHEN OLD.template<>NEW.template BEGIN DELETE FROM account_vault_stack_state WHERE character_id=OLD.character_id AND space=0 AND slot=OLD.slot; END;`

func (s *Store) accountVaultPrepare(ctx context.Context, tx *sql.Tx, role int64, r *catalog.AccountVaultRules, lookup func(uint32) (catalog.Item, bool)) (string, error) {
	var account string
	if r == nil || lookup == nil {
		return account, fmt.Errorf("account vault source unavailable")
	}
	if e := tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&account); e != nil {
		return account, e
	}
	if _, e := tx.ExecContext(ctx, accountVaultSchema); e != nil {
		return account, e
	}
	var found bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_vaults WHERE account=?)", account).Scan(&found); e != nil || found {
		return account, e
	}
	var capacity, legacy uint16
	var gold uint32
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_account_storage') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_account_storage_item') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character')").Scan(&found); e != nil {
		return account, e
	}
	if found {
		var oldID, count int64
		if e := tx.QueryRowContext(ctx, `SELECT coalesce(min(l.account_id),0),count(DISTINCT l.account_id) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE c.account=?`, account).Scan(&oldID, &count); e != nil {
			return account, e
		}
		if count > 1 {
			return account, fmt.Errorf("ambiguous legacy shared account")
		}
		if count == 1 {
			var owners int
			if e := tx.QueryRowContext(ctx, `SELECT count(DISTINCT c.account) FROM characters c JOIN legacy_character l ON c.id=l.character_id WHERE l.account_id=?`, oldID).Scan(&owners); e != nil || owners != 1 {
				return account, fmt.Errorf("legacy shared account maps to multiple owners")
			}
			e := tx.QueryRowContext(ctx, "SELECT capacity,gold FROM legacy_account_storage WHERE account_id=?", oldID).Scan(&legacy, &gold)
			if e != nil && e != sql.ErrNoRows {
				return account, e
			}
			if e == nil {
				capacity = legacy
				if capacity > r.Max() {
					capacity = r.Max()
				}
				if tier, ok := r.Tier(capacity); capacity != 0 && (!ok || gold > tier.GoldLimit) {
					return account, fmt.Errorf("legacy shared account exceeds current PVF tier")
				}
				rows, e := tx.QueryContext(ctx, "SELECT instance_id,item_id,slot,state,sockets,auxiliary,fusion FROM legacy_account_storage_item WHERE account_id=? ORDER BY slot", oldID)
				if e != nil {
					return account, e
				}
				type raw struct {
					id            int64
					t             uint32
					slot          uint16
					b, sc, ax, fu []byte
				}
				var items []raw
				for rows.Next() {
					var x raw
					if e = rows.Scan(&x.id, &x.t, &x.slot, &x.b, &x.sc, &x.ax, &x.fu); e != nil {
						rows.Close()
						return account, e
					}
					items = append(items, x)
				}
				e = rows.Err()
				rows.Close()
				if e != nil {
					return account, e
				}
				for _, i := range items {
					def, ok := lookup(i.t)
					if !ok || i.slot >= capacity || len(i.b) != 212 || binary.LittleEndian.Uint32(i.b[2:6]) != i.t || len(i.sc)+len(i.ax)+len(i.fu) != 0 {
						return account, fmt.Errorf("legacy shared item %d cannot be materialized without loss", i.id)
					}
					var qty uint32
					var id int64
					if def.Stackable {
						qty = binary.LittleEndian.Uint32(i.b[6:10])
						if qty == 0 || qty > catalog.EffectiveStackLimit(def.StackLimit) {
							return account, fmt.Errorf("legacy shared stack invalid")
						}
					} else {
						// Keep the original instance in native item storage, parked outside the personal bag.
						e = tx.QueryRowContext(ctx, "INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,12,?,?,?,?) RETURNING id", role, i.slot, i.t, binary.LittleEndian.Uint16(i.b[11:13]), fmt.Sprintf("csharp-shared:%d", i.id)).Scan(&id)
						if e != nil {
							return account, e
						}
						if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,'account-vault-migration')", id, role, i.b); e != nil {
							return account, e
						}
					}
					if _, e = tx.ExecContext(ctx, "INSERT INTO account_vault_items VALUES(?,?,?,?,?,?)", account, i.slot, i.t, qty, id, i.b); e != nil {
						return account, e
					}
				}
			}
		}
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO account_vaults VALUES(?,?,?,?)", account, capacity, legacy, gold)
	return account, e
}
func readAccountVault(ctx context.Context, tx *sql.Tx, account string) (AccountVaultState, error) {
	var s AccountVaultState
	if e := tx.QueryRowContext(ctx, "SELECT slots,legacy_slots,gold FROM account_vaults WHERE account=?", account).Scan(&s.Capacity, &s.LegacyCapacity, &s.Gold); e != nil {
		return s, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT slot,template,quantity,item_id,state FROM account_vault_items WHERE account=? ORDER BY slot", account)
	if e != nil {
		return s, e
	}
	defer rows.Close()
	for rows.Next() {
		i := Item{Space: AccountVaultSpace}
		if e = rows.Scan(&i.Slot, &i.Template, &i.Quantity, &i.ID, &i.State); e != nil {
			return s, e
		}
		if i.Slot >= s.Capacity || len(i.State) != 212 {
			return s, fmt.Errorf("invalid account vault row")
		}
		i.Durability = binary.LittleEndian.Uint16(i.State[11:13])
		s.Items = append(s.Items, i)
	}
	return s, rows.Err()
}
func (s *Store) AccountVault(ctx context.Context, role int64, r *catalog.AccountVaultRules, lookup func(uint32) (catalog.Item, bool)) (AccountVaultState, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return AccountVaultState{}, e
	}
	defer tx.Rollback()
	account, e := s.accountVaultPrepare(ctx, tx, role, r, lookup)
	if e != nil {
		return AccountVaultState{}, e
	}
	v, e := readAccountVault(ctx, tx, account)
	if e != nil {
		return v, e
	}
	return v, tx.Commit()
}
func accountVaultReceipt(ctx context.Context, tx *sql.Tx, account string, role int64, key string, identity []byte) (uint32, bool, error) {
	if key == "" || len(key) > 160 || len(identity) == 0 {
		return 0, false, fmt.Errorf("invalid account vault receipt")
	}
	var other int64
	var hash []byte
	var amount uint32
	h := sha256.Sum256(identity)
	e := tx.QueryRowContext(ctx, "SELECT role,hash,amount FROM account_vault_replay WHERE account=? AND operation_key=?", account, key).Scan(&other, &hash, &amount)
	if e == sql.ErrNoRows {
		return 0, false, nil
	}
	if e != nil {
		return 0, false, e
	}
	if other != role || !bytes.Equal(hash, h[:]) {
		return 0, false, fmt.Errorf("conflicting account vault receipt")
	}
	return amount, true, nil
}
func saveAccountVaultReceipt(ctx context.Context, tx *sql.Tx, account string, role int64, key string, identity []byte, amount uint32) error {
	h := sha256.Sum256(identity)
	_, e := tx.ExecContext(ctx, "INSERT INTO account_vault_replay VALUES(?,?,?,?,?)", account, key, role, h[:], amount)
	return e
}
func (s *Store) AccountVaultGold(ctx context.Context, role int64, r *catalog.AccountVaultRules, lookup func(uint32) (catalog.Item, bool), key string, identity []byte, amount uint32, deposit bool) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	account, e := s.accountVaultPrepare(ctx, tx, role, r, lookup)
	if e != nil {
		return e
	}
	if _, ok, e := accountVaultReceipt(ctx, tx, account, role, key, identity); e != nil || ok {
		return e
	}
	v, e := readAccountVault(ctx, tx, account)
	if e != nil {
		return e
	}
	tier, ok := r.Tier(v.Capacity)
	if !ok || amount == 0 {
		return fmt.Errorf("account vault gold unavailable")
	}
	var wallet uint32
	if e = tx.QueryRowContext(ctx, "SELECT gold FROM wallets WHERE character_id=?", role).Scan(&wallet); e != nil {
		return e
	}
	if deposit {
		if amount > wallet || uint64(v.Gold)+uint64(amount) > uint64(tier.GoldLimit) {
			return fmt.Errorf("insufficient gold or shared gold cap")
		}
		wallet -= amount
		v.Gold += amount
	} else {
		if amount > v.Gold || uint64(wallet)+uint64(amount) > ^uint64(0)>>32 {
			return fmt.Errorf("insufficient shared gold or wallet cap")
		}
		wallet += amount
		v.Gold -= amount
	}
	if _, e = tx.ExecContext(ctx, "UPDATE wallets SET gold=? WHERE character_id=?", wallet, role); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE account_vaults SET gold=? WHERE account=?", v.Gold, account); e != nil {
		return e
	}
	if e = saveAccountVaultReceipt(ctx, tx, account, role, key, identity, amount); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) UpgradeAccountVault(ctx context.Context, role int64, r *catalog.AccountVaultRules, lookup func(uint32) (catalog.Item, bool), key string, identity []byte, create bool) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	account, e := s.accountVaultPrepare(ctx, tx, role, r, lookup)
	if e != nil {
		return e
	}
	if _, ok, e := accountVaultReceipt(ctx, tx, account, role, key, identity); e != nil || ok {
		return e
	}
	if s.nativeVaultRules != nil && s.vaultRules != nil {
		if _, e = s.upgradeAccountVault(ctx, tx, role, create, 0, false); e != nil {
			return e
		}
		if e = saveAccountVaultReceipt(ctx, tx, account, role, key, identity, 0); e != nil {
			return e
		}
		return tx.Commit()
	}

	v, e := readAccountVault(ctx, tx, account)
	if e != nil {
		return e
	}
	tier, ok := r.Next(v.Capacity)
	var level byte
	if e = tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=?", role).Scan(&level); e != nil {
		return e
	}
	if !ok || level < r.RequiredLevel || create != (v.Capacity == 0) || tier.Ticket > 0 || tier.MaterialCount > 0 || tier.Cost == 0 {
		return fmt.Errorf("account vault upgrade requires next applicable PVF tier")
	}
	res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", tier.Cost, role, tier.Cost)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("insufficient gold")
	}
	if _, e = tx.ExecContext(ctx, "UPDATE account_vaults SET slots=? WHERE account=?", tier.Capacity, account); e != nil {
		return e
	}
	if e = saveAccountVaultReceipt(ctx, tx, account, role, key, identity, 0); e != nil {
		return e
	}
	return tx.Commit()
}

// AccountVault movement uses shared account endpoints and the native ordinary
// personal bag/vault endpoints. Parked equipment keeps its durable instance ID.
func (s *Store) MoveAccountVault(ctx context.Context, role int64, r *catalog.AccountVaultRules, lookup func(uint32) (catalog.Item, bool), key string, identity []byte, m BagMove) (uint32, error) {
	if m.FromSpace != AccountVaultSpace && m.ToSpace != AccountVaultSpace || m.FromSpace == m.ToSpace && m.FromSlot == m.ToSlot {
		return 0, fmt.Errorf("invalid shared endpoints")
	}
	validSpace := func(v byte) bool { return v == 0 || v == VaultSpace || v == AccountVaultSpace }
	if !validSpace(m.FromSpace) || !validSpace(m.ToSpace) {
		return 0, fmt.Errorf("unsupported shared inventory container")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	account, e := s.accountVaultPrepare(ctx, tx, role, r, lookup)
	if e != nil {
		return 0, e
	}
	if n, ok, e := accountVaultReceipt(ctx, tx, account, role, key, identity); e != nil || ok {
		return n, e
	}
	v, e := readAccountVault(ctx, tx, account)
	if e != nil {
		return 0, e
	}
	if v.Capacity == 0 {
		return 0, fmt.Errorf("shared vault unavailable")
	}
	if e = s.ensureVaultTables(ctx, tx); e != nil {
		return 0, e
	}
	personal, e := s.vaultSlots(ctx, tx, role)
	if e != nil {
		return 0, e
	}
	src, dst := VaultEndpoint{m.FromSpace, m.FromSlot, m.FromID}, VaultEndpoint{m.ToSpace, m.ToSlot, m.ToID}
	type moving struct {
		Item
		owner int64
	}
	get := func(ep VaultEndpoint) (moving, bool, error) {
		if ep.Space == AccountVaultSpace {
			for _, i := range v.Items {
				if i.Slot == ep.Slot {
					var owner int64
					if i.ID != 0 {
						if e := tx.QueryRowContext(ctx, "SELECT character_id FROM items WHERE id=? AND space=12", i.ID).Scan(&owner); e != nil {
							return moving{}, false, e
						}
					}
					return moving{i, owner}, true, nil
				}
			}
			return moving{}, false, nil
		}
		i, ok, e := spaceItemAt(ctx, tx, role, ep.Space, ep.Slot)
		if e != nil || !ok {
			return moving{}, ok, e
		}
		if i.ID != 0 {
			if e = tx.QueryRowContext(ctx, "SELECT state FROM item_growth WHERE item_id=? AND character_id=?", i.ID, role).Scan(&i.State); e != nil && e != sql.ErrNoRows {
				return moving{}, false, e
			}
			// Equipment with external avatar links or unsupported rich fusion cannot cross accounts.
			var hasLinks bool
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character_item_appearance')").Scan(&hasLinks); e != nil {
				return moving{}, false, e
			}
			if hasLinks {
				var linked bool
				if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM legacy_character_item_appearance a JOIN items i ON i.id=? WHERE i.origin IN ('csharp-migration:'||a.base_instance,'csharp-migration:'||a.look_instance))`, i.ID).Scan(&linked); e != nil || linked {
					return moving{}, false, fmt.Errorf("linked appearance cannot enter shared storage")
				}
			}
		} else {
			e = tx.QueryRowContext(ctx, "SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=? AND slot=? AND template=?", role, ep.Space, ep.Slot, i.Template).Scan(&i.State)
			if e != nil && e != sql.ErrNoRows {
				return moving{}, false, e
			}
		}
		if len(i.State) == 0 {
			i.State = make([]byte, 212)
			binary.LittleEndian.PutUint32(i.State[2:], i.Template)
			binary.LittleEndian.PutUint16(i.State[11:], i.Durability)
		}
		return moving{i, role}, true, nil
	}
	a, ap, e := get(src)
	if e != nil {
		return 0, e
	}
	b, bp, e := get(dst)
	if e != nil {
		return 0, e
	}
	if a.Template != src.Template || b.Template != dst.Template || !ap && !bp {
		return 0, fmt.Errorf("stale shared inventory identities")
	}
	if !ap {
		a, b = b, a
		src, dst = dst, src
		ap, bp = bp, ap
	}
	place := func(i moving, ep VaultEndpoint) bool {
		d, ok := lookup(i.Template)
		if !ok || d.Stackable != (i.Quantity > 0) || len(i.State) != 212 || binary.LittleEndian.Uint32(i.State[2:6]) != i.Template {
			return false
		}
		if ep.Space == AccountVaultSpace {
			return ep.Slot < v.Capacity && catalog.AccountVaultAllows(d, i.State)
		}
		if ep.Space == VaultSpace {
			return ep.Slot < personal && !d.Stackable || ep.Slot < personal && d.Stackable
		}
		return compatibleBagSlot(d, ep.Slot) && ep.Slot != 1
	}
	// Legacy items may leave safely even when current attach rules prohibit deposits.
	if !place(a, dst) || bp && !place(b, src) {
		return 0, fmt.Errorf("item not permitted at destination")
	}
	if dst.Space == 0 {
		if e = checkInventoryDestination(ctx, tx, role, dst.Slot); e != nil {
			return 0, e
		}
	}
	clear := func(i moving, ep VaultEndpoint) error {
		if ep.Space == AccountVaultSpace {
			_, e := tx.ExecContext(ctx, "DELETE FROM account_vault_items WHERE account=? AND slot=?", account, ep.Slot)
			if e != nil {
				return e
			}
		}
		if i.ID > 0 {
			// Park temporarily in a detached slot keyed by the original instance ID.
			_, e := tx.ExecContext(ctx, "UPDATE items SET space=255,slot=-id WHERE id=? AND character_id=?", i.ID, i.owner)
			return e
		}
		if ep.Space == AccountVaultSpace {
			return nil
		}
		if e := clearSpaceSlot(ctx, tx, role, ep.Space, ep.Slot); e != nil {
			return e
		}
		_, e := tx.ExecContext(ctx, "DELETE FROM account_vault_stack_state WHERE character_id=? AND space=? AND slot=?", role, ep.Space, ep.Slot)
		return e
	}
	write := func(i moving, ep VaultEndpoint) error {
		state := append([]byte(nil), i.State...)
		binary.LittleEndian.PutUint16(state, ep.Slot)
		if i.Quantity > 0 {
			binary.LittleEndian.PutUint32(state[6:10], i.Quantity)
		}
		if i.ID > 0 {
			destOwner := role
			if ep.Space == AccountVaultSpace {
				destOwner = i.owner
			}
			if _, e := tx.ExecContext(ctx, "UPDATE items SET character_id=?,space=?,slot=? WHERE id=?", destOwner, ep.Space, ep.Slot, i.ID); e != nil {
				return e
			}
			if _, e := tx.ExecContext(ctx, "UPDATE item_growth SET character_id=? WHERE item_id=?", destOwner, i.ID); e != nil {
				return e
			}
		}
		if ep.Space == AccountVaultSpace {
			_, e := tx.ExecContext(ctx, "INSERT INTO account_vault_items VALUES(?,?,?,?,?,?)", account, ep.Slot, i.Template, i.Quantity, i.ID, state)
			return e
		}
		if i.Quantity > 0 {
			if e := writeStackable(ctx, tx, role, ep.Space, ep.Slot, i.Template, i.Quantity); e != nil {
				return e
			}
			_, e := tx.ExecContext(ctx, "INSERT OR REPLACE INTO account_vault_stack_state VALUES(?,?,?,?,?)", role, ep.Space, ep.Slot, i.Template, state)
			return e
		}
		return nil
	}
	amount := m.Amount
	if a.Quantity == 0 {
		if amount > 1 {
			return 0, fmt.Errorf("cannot split equipment")
		}
		amount = 1
	}
	if a.Quantity > 0 && amount > a.Quantity {
		return 0, fmt.Errorf("insufficient shared stack")
	}
	if e = clear(a, src); e != nil {
		return 0, e
	}
	if bp {
		if e = clear(b, dst); e != nil {
			return 0, e
		}
	}
	if a.Quantity > 0 && amount > 0 && (!bp || b.Template == a.Template && b.Quantity > 0) {
		def, _ := lookup(a.Template)
		limit := catalog.EffectiveStackLimit(def.StackLimit)
		if bp && !bytes.Equal(a.State[10:], b.State[10:]) {
			return 0, fmt.Errorf("incompatible shared stack instance attributes")
		}
		if b.Quantity > limit || amount > limit-b.Quantity {
			return 0, fmt.Errorf("shared stack limit")
		}
		moved := a
		bq := b.Quantity
		moved.Quantity = bq + amount
		if amount < a.Quantity {
			a.Quantity -= amount
			if e = write(a, src); e != nil {
				return 0, e
			}
		}
		if e = write(moved, dst); e != nil {
			return 0, e
		}
	} else {
		if a.Quantity > 0 && amount > 0 && amount != a.Quantity {
			return 0, fmt.Errorf("cannot partially swap different items")
		}
		if e = write(a, dst); e != nil {
			return 0, e
		}
		if bp {
			if e = write(b, src); e != nil {
				return 0, e
			}
		}
	}
	if e = saveAccountVaultReceipt(ctx, tx, account, role, key, identity, amount); e != nil {
		return 0, e
	}
	return amount, tx.Commit()
}
func (s *Store) OverlayAccountVaultStacks(ctx context.Context, role int64, items []Item) error {
	// Query only when the feature was initialized, preserving ordinary V7 behavior.
	var exists bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='account_vault_stack_state')").Scan(&exists); e != nil || !exists {
		return e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT space,slot,template,state FROM account_vault_stack_state WHERE character_id=?", role)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var space byte
		var slot uint16
		var template uint32
		var b []byte
		if e = rows.Scan(&space, &slot, &template, &b); e != nil {
			return e
		}
		for n := range items {
			i := &items[n]
			if i.Space == space && i.Slot == slot && i.Template == template && i.Quantity > 0 && len(b) == 212 {
				i.State = append([]byte(nil), b...)
				binary.LittleEndian.PutUint16(i.State, i.Slot)
				binary.LittleEndian.PutUint32(i.State[6:], i.Quantity)
			}
		}
	}
	return rows.Err()
}

func (s *Store) SortAccountVault(ctx context.Context, role int64, r *catalog.AccountVaultRules, lookup func(uint32) (catalog.Item, bool), key string, identity []byte, slots []uint16) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	account, e := s.accountVaultPrepare(ctx, tx, role, r, lookup)
	if e != nil {
		return e
	}
	if _, ok, e := accountVaultReceipt(ctx, tx, account, role, key, identity); e != nil || ok {
		return e
	}
	v, e := readAccountVault(ctx, tx, account)
	if e != nil {
		return e
	}
	if len(slots) > int(v.Capacity) {
		return fmt.Errorf("shared sort over capacity")
	}
	seen := map[uint16]bool{}
	for _, n := range slots {
		if n >= uint16(len(slots)) || seen[n] {
			return fmt.Errorf("shared sort not permutation")
		}
		seen[n] = true
	}
	for _, i := range v.Items {
		if int(i.Slot) < len(slots) && slots[i.Slot] != i.Slot {
			if _, e = tx.ExecContext(ctx, "DELETE FROM account_vault_items WHERE account=? AND slot=?", account, i.Slot); e != nil {
				return e
			}
			if i.ID > 0 {
				if _, e = tx.ExecContext(ctx, "UPDATE items SET space=255,slot=-id WHERE id=? AND space=12", i.ID); e != nil {
					return e
				}
			}
		}
	}
	for _, i := range v.Items {
		if int(i.Slot) < len(slots) && slots[i.Slot] != i.Slot {
			dst := slots[i.Slot]
			state := append([]byte(nil), i.State...)
			binary.LittleEndian.PutUint16(state, dst)
			if i.ID > 0 {
				if _, e = tx.ExecContext(ctx, "UPDATE items SET space=12,slot=? WHERE id=?", dst, i.ID); e != nil {
					return e
				}
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO account_vault_items VALUES(?,?,?,?,?,?)", account, dst, i.Template, i.Quantity, i.ID, state); e != nil {
				return e
			}
		}
	}
	if e = saveAccountVaultReceipt(ctx, tx, account, role, key, identity, 0); e != nil {
		return e
	}
	return tx.Commit()
}
