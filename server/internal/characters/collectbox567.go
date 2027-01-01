package characters

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

const CollectBoxPermanentExpiry567 int64 = math.MaxInt64

type CollectBoxSnapshot567 struct {
	Account   string
	Box       byte
	Revision  int64
	ExpiresAt int64
	Items     []uint32
}

func (s CollectBoxSnapshot567) Active(now time.Time) bool { return s.ExpiresAt > now.Unix() }

func collectBoxAccount567(ctx context.Context, tx *sql.Tx, role int64) (string, error) {
	var a string
	if e := tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=?", role).Scan(&a); e != nil {
		return "", e
	}
	if a == "" || strings.HasPrefix(a, "deleted:") {
		return "", fmt.Errorf("inactive collectbox owner")
	}
	return a, nil
}

// Ensure/restore the independent account-owned collection. Legacy tables are
// evidence only and are never modified. Import each verified account once.
func (s *Store) OpenCollectBox567(ctx context.Context, rules *catalog.CollectBox567) error {
	if rules == nil || len(rules.BoxIDs()) == 0 {
		return fmt.Errorf("missing collectbox rules")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS account_collectbox567(account TEXT PRIMARY KEY,selected_box INTEGER NOT NULL CHECK(selected_box BETWEEN 1 AND 255),revision INTEGER NOT NULL CHECK(revision>=0))`,
		`CREATE TABLE IF NOT EXISTS account_collectbox_expiry567(account TEXT NOT NULL,box_id INTEGER NOT NULL CHECK(box_id BETWEEN 1 AND 255),expires_at INTEGER NOT NULL CHECK(expires_at>0),PRIMARY KEY(account,box_id))`,
		`CREATE TABLE IF NOT EXISTS account_collectbox_item567(account TEXT NOT NULL,box_id INTEGER NOT NULL CHECK(box_id BETWEEN 1 AND 255),template INTEGER NOT NULL CHECK(template BETWEEN 1 AND 4294967294),source_instance INTEGER NOT NULL CHECK(source_instance>=0),source_slot INTEGER NOT NULL CHECK(source_slot BETWEEN 0 AND 65535),state BLOB NOT NULL CHECK(length(state)=212),PRIMARY KEY(account,box_id,template))`,
		`CREATE TABLE IF NOT EXISTS account_collectbox_migration567(legacy_account INTEGER PRIMARY KEY,account TEXT NOT NULL UNIQUE)`} {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN('legacy_character','legacy_account_collectbox','legacy_account_collectbox_expiration','legacy_account_collectbox_item')`).Scan(&count); e != nil {
		return e
	}
	if count == 0 || count == 1 { // a fresh or separately restored account has no legacy box records
		var n int
		if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_character'`).Scan(&n); e != nil {
			return e
		}
		if n != count {
			return fmt.Errorf("incomplete legacy collectbox schema")
		}
		return tx.Commit()
	}
	if count != 4 {
		return fmt.Errorf("incomplete legacy collectbox schema")
	}
	type oldAccount struct {
		id, revision int64
		box          byte
	}
	rows, e := tx.QueryContext(ctx, `SELECT account_id,selected_box,revision FROM legacy_account_collectbox ORDER BY account_id`)
	if e != nil {
		return e
	}
	var old []oldAccount
	for rows.Next() {
		var x oldAccount
		if e = rows.Scan(&x.id, &x.box, &x.revision); e != nil {
			rows.Close()
			return e
		}
		old = append(old, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, x := range old {
		var mapped string
		e = tx.QueryRowContext(ctx, `SELECT account FROM account_collectbox_migration567 WHERE legacy_account=?`, x.id).Scan(&mapped)
		if e == nil {
			continue
		}
		if e != sql.ErrNoRows {
			return e
		}
		// An old account may only map to one active account, proved by matching
		// the original character IDs and names (the current save is 71/71).
		var matches, accounts int
		if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT c.account),count(*),coalesce(min(c.account),'') FROM legacy_character l JOIN characters c ON c.id=l.character_id AND c.name=l.name WHERE l.account_id=? AND c.account NOT LIKE 'deleted:%' AND c.account<>''`, x.id).Scan(&accounts, &matches, &mapped); e != nil {
			return e
		}
		if matches == 0 {
			continue
		} // unselected/unmigrated legacy owners stay untouched
		if accounts != 1 || mapped == "" || x.revision < 0 || rules.Boxes[x.box] == nil {
			return fmt.Errorf("ambiguous or unsupported legacy collectbox owner %d", x.id)
		}
		var foreign int
		if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT l.account_id) FROM legacy_character l JOIN characters c ON c.id=l.character_id AND c.name=l.name WHERE c.account=?`, mapped).Scan(&foreign); e != nil {
			return e
		}
		if foreign != 1 {
			return fmt.Errorf("multiple legacy owners map to same account")
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO account_collectbox567 VALUES(?,?,?)`, mapped, x.box, x.revision); e != nil {
			return fmt.Errorf("existing account state cannot be overwritten: %w", e)
		}
		expiry, e := tx.QueryContext(ctx, `SELECT box_id,expires_at FROM legacy_account_collectbox_expiration WHERE account_id=? ORDER BY box_id`, x.id)
		if e != nil {
			return e
		}
		deadlines := map[byte]int64{}
		for expiry.Next() {
			var b byte
			var deadline int64
			if e = expiry.Scan(&b, &deadline); e != nil {
				expiry.Close()
				return e
			}
			if rules.Boxes[b] == nil || deadline <= 0 || deadlines[b] != 0 {
				expiry.Close()
				return fmt.Errorf("invalid legacy collectbox expiration")
			}
			deadlines[b] = deadline
		}
		e = expiry.Err()
		expiry.Close()
		if e != nil {
			return e
		}
		for _, b := range rules.BoxIDs() {
			deadline := deadlines[b]
			if deadline == 0 {
				deadline = CollectBoxPermanentExpiry567
			}
			if _, e = tx.ExecContext(ctx, `INSERT INTO account_collectbox_expiry567 VALUES(?,?,?)`, mapped, b, deadline); e != nil {
				return e
			}
		}
		items, e := tx.QueryContext(ctx, `SELECT box_id,item_id,source_instance,source_space,source_slot,state,sockets,auxiliary,fusion,avatar_suffix FROM legacy_account_collectbox_item WHERE account_id=?`, x.id)
		if e != nil {
			return e
		}
		type held struct {
			box      byte
			item     uint32
			instance int64
			slot     uint16
			state    []byte
		}
		var retained []held
		for items.Next() {
			var h held
			var space, suffix int64
			var sockets, aux, fusion []byte
			if e = items.Scan(&h.box, &h.item, &h.instance, &space, &h.slot, &h.state, &sockets, &aux, &fusion, &suffix); e != nil {
				items.Close()
				return e
			}
			if !rules.Contains(h.box, h.item) || h.instance <= 0 || space != 0 || !plainCollectBoxOrb567(h.slot, h.item, h.state) || len(sockets)+len(aux)+len(fusion) != 0 || suffix != 0 {
				items.Close()
				return fmt.Errorf("unsupported legacy collectbox item %d", h.item)
			}
			retained = append(retained, h)
		}
		e = items.Err()
		items.Close()
		if e != nil {
			return e
		}
		for _, h := range retained {
			if _, e = tx.ExecContext(ctx, `INSERT INTO account_collectbox_item567 VALUES(?,?,?,?,?,?)`, mapped, h.box, h.item, h.instance, h.slot, h.state); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO account_collectbox_migration567 VALUES(?,?)`, x.id, mapped); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// CN stackables in Go have no opaque state. Migrate only the observed plain
// 212-byte orbs (slot, template, quantity=1, no other state), refusing to
// discard any unexpected decoration, lock, suffix, fusion or special data.
func plainCollectBoxOrb567(slot uint16, item uint32, state []byte) bool {
	return len(state) == 212 && binary.LittleEndian.Uint16(state) == slot && binary.LittleEndian.Uint32(state[2:]) == item && binary.LittleEndian.Uint32(state[6:]) == 1 && bytes.Equal(state[10:], make([]byte, 202))
}
func newCollectBoxOrb567(slot uint16, item uint32) []byte {
	b := make([]byte, 212)
	binary.LittleEndian.PutUint16(b, slot)
	binary.LittleEndian.PutUint32(b[2:], item)
	binary.LittleEndian.PutUint32(b[6:], 1)
	return b
}

func initializeCollectBox567(ctx context.Context, tx *sql.Tx, account string, rules *catalog.CollectBox567) error {
	ids := rules.BoxIDs()
	if len(ids) == 0 {
		return fmt.Errorf("no collectbox rules")
	}
	// For a fresh account use the latest box, as in the prior working source.
	if _, e := tx.ExecContext(ctx, `INSERT INTO account_collectbox567 VALUES(?,?,1) ON CONFLICT(account) DO NOTHING`, account, ids[len(ids)-1]); e != nil {
		return e
	}
	for _, id := range ids {
		if _, e := tx.ExecContext(ctx, `INSERT INTO account_collectbox_expiry567 VALUES(?,?,?) ON CONFLICT(account,box_id) DO NOTHING`, account, id, CollectBoxPermanentExpiry567); e != nil {
			return e
		}
	}
	return nil
}
func readCollectBox567(ctx context.Context, tx *sql.Tx, account string, rules *catalog.CollectBox567) (CollectBoxSnapshot567, error) {
	out := CollectBoxSnapshot567{Account: account}
	if e := tx.QueryRowContext(ctx, `SELECT a.selected_box,a.revision,e.expires_at FROM account_collectbox567 a JOIN account_collectbox_expiry567 e ON a.account=e.account AND a.selected_box=e.box_id WHERE a.account=?`, account).Scan(&out.Box, &out.Revision, &out.ExpiresAt); e != nil {
		return out, e
	}
	if rules.Boxes[out.Box] == nil || out.ExpiresAt <= 0 {
		return out, fmt.Errorf("unknown selected collectbox")
	}
	rows, e := tx.QueryContext(ctx, `SELECT template,source_slot,state FROM account_collectbox_item567 WHERE account=? AND box_id=? ORDER BY template`, account, out.Box)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var id uint32
		var slot uint16
		var state []byte
		if e = rows.Scan(&id, &slot, &state); e != nil {
			return out, e
		}
		if !rules.Contains(out.Box, id) || !plainCollectBoxOrb567(slot, id, state) {
			return out, fmt.Errorf("damaged collectbox item %d", id)
		}
		out.Items = append(out.Items, id)
	}
	return out, rows.Err()
}
func (s *Store) CollectBox567(ctx context.Context, role int64, rules *catalog.CollectBox567) (CollectBoxSnapshot567, error) {
	var out CollectBoxSnapshot567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	a, e := collectBoxAccount567(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if e = initializeCollectBox567(ctx, tx, a, rules); e != nil {
		return out, e
	}
	out, e = readCollectBox567(ctx, tx, a, rules)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
func (s *Store) SelectCollectBox567(ctx context.Context, role int64, box byte, rules *catalog.CollectBox567) (CollectBoxSnapshot567, error) {
	var out CollectBoxSnapshot567
	if rules == nil || rules.Boxes[box] == nil {
		return out, fmt.Errorf("unknown collectbox %d", box)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	a, e := collectBoxAccount567(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if e = initializeCollectBox567(ctx, tx, a, rules); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE account_collectbox567 SET selected_box=?,revision=revision+CASE WHEN selected_box=? THEN 0 ELSE 1 END WHERE account=?`, box, box, a); e != nil {
		return out, e
	}
	out, e = readCollectBox567(ctx, tx, a, rules)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// The account revision invalidates stale moves. A preflight can build the
// actual bag and snapshot packets before commit, while the Store's sole DB
// connection is held; it must not query this Store or send packets.
type CollectBoxPreview567 func(CollectBoxSnapshot567, Item, bool) error

func (s *Store) PlaceCollectBox567(ctx context.Context, role int64, box byte, slot uint16, def catalog.Item, rules *catalog.CollectBox567, rev int64, now time.Time, preview CollectBoxPreview567) (CollectBoxSnapshot567, Item, bool, error) {
	var out CollectBoxSnapshot567
	var row Item
	if !rules.Contains(box, def.ID) || !def.Stackable || !compatibleBagSlot(def, slot) {
		return out, row, false, fmt.Errorf("invalid collectbox orb source")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, row, false, e
	}
	defer tx.Rollback()
	a, e := collectBoxAccount567(ctx, tx, role)
	if e != nil {
		return out, row, false, e
	}
	out, e = readCollectBox567(ctx, tx, a, rules)
	if e != nil {
		return out, row, false, e
	}
	if out.Box != box || out.Revision != rev || !out.Active(now) {
		return out, row, false, fmt.Errorf("inactive or stale collectbox")
	}
	for _, item := range out.Items {
		if item == def.ID {
			return out, row, false, fmt.Errorf("orb already placed")
		}
	}
	// Only the exact ordinary stackable row may be debited, never a same-ID
	// item in another character or container.
	if e = checkInventoryDestination(ctx, tx, role, slot); e != nil {
		return out, row, false, e
	}
	var qty uint32
	var collision int
	if e = tx.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=?`, role, slot, def.ID).Scan(&qty); e != nil || qty == 0 {
		return out, row, false, fmt.Errorf("missing orb stack at source")
	}
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM items WHERE character_id=? AND space=0 AND slot=?`, role, slot).Scan(&collision); e != nil || collision != 0 {
		return out, row, false, fmt.Errorf("ambiguous orb source")
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO account_collectbox_item567 VALUES(?,?,?,?,?,?)`, a, box, def.ID, 0, slot, newCollectBoxOrb567(slot, def.ID)); e != nil {
		return out, row, false, e
	}
	if qty == 1 {
		_, e = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=1`, role, slot, def.ID)
	} else {
		_, e = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=? AND quantity=?`, role, slot, def.ID, qty)
	}
	if e != nil {
		return out, row, false, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE account_collectbox567 SET revision=revision+1 WHERE account=? AND revision=?`, a, rev); e != nil {
		return out, row, false, e
	}
	out, e = readCollectBox567(ctx, tx, a, rules)
	if e != nil {
		return out, row, false, e
	}
	row = Item{Space: 0, Slot: slot, Template: def.ID, Quantity: qty - 1}
	if preview != nil {
		if e = preview(out, row, qty > 1); e != nil {
			return out, row, false, e
		}
	}
	return out, row, qty > 1, tx.Commit()
}

func (s *Store) TakeCollectBox567(ctx context.Context, role int64, box byte, def catalog.Item, rules *catalog.CollectBox567, rev int64, preview CollectBoxPreview567) (CollectBoxSnapshot567, Item, error) {
	var out CollectBoxSnapshot567
	var row Item
	lo, hi, ok := StackableSlotRange(def.Kind)
	if !rules.Contains(box, def.ID) || !def.Stackable || !ok {
		return out, row, fmt.Errorf("invalid collectbox return orb")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, row, e
	}
	defer tx.Rollback()
	a, e := collectBoxAccount567(ctx, tx, role)
	if e != nil {
		return out, row, e
	}
	out, e = readCollectBox567(ctx, tx, a, rules)
	if e != nil {
		return out, row, e
	}
	if out.Box != box || out.Revision != rev {
		return out, row, fmt.Errorf("stale collectbox")
	}
	var has bool
	for _, item := range out.Items {
		if item == def.ID {
			has = true
			break
		}
	}
	if !has {
		return out, row, fmt.Errorf("orb not owned")
	}
	// Existing stackPickup honors the item page, unlocked inventory tier,
	// stack limits, and merges only identical plain stacks. One orb is moved.
	rows, e := stackPickup(ctx, tx, role, def.ID, 1, catalog.EffectiveStackLimit(def.StackLimit), [2]uint16{lo, hi})
	if e != nil {
		return out, row, e
	}
	if len(rows) != 1 {
		return out, row, fmt.Errorf("collectbox return did not place exactly one orb")
	}
	row = rows[0]
	if _, e = tx.ExecContext(ctx, `DELETE FROM account_collectbox_item567 WHERE account=? AND box_id=? AND template=?`, a, box, def.ID); e != nil {
		return out, row, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE account_collectbox567 SET revision=revision+1 WHERE account=? AND revision=?`, a, rev); e != nil {
		return out, row, e
	}
	out, e = readCollectBox567(ctx, tx, a, rules)
	if e != nil {
		return out, row, e
	}
	if preview != nil {
		if e = preview(out, row, true); e != nil {
			return out, row, e
		}
	}
	return out, row, tx.Commit()
}

// Read account mapping for gateway fame projection. The cache never assigns
// another owner's box to a role just because the role was absent at startup.
func (s *Store) CollectBoxRoleAccounts567(ctx context.Context) (map[int64]string, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT id,account FROM characters WHERE account<>'' AND account NOT LIKE 'deleted:%'`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var a string
		if e = rows.Scan(&id, &a); e != nil {
			return nil, e
		}
		out[id] = a
	}
	return out, rows.Err()
}
