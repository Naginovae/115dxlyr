package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"time"
)

const adventureBookSchema567 = `CREATE TABLE IF NOT EXISTS explorer_book_owner567(account TEXT PRIMARY KEY,legacy_account INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS explorer_book_item567(account TEXT NOT NULL,book INTEGER NOT NULL,item INTEGER NOT NULL,PRIMARY KEY(account,book,item));
CREATE TABLE IF NOT EXISTS explorer_book_group567(account TEXT NOT NULL,book INTEGER NOT NULL,group_id INTEGER NOT NULL,PRIMARY KEY(account,book,group_id));
CREATE TABLE IF NOT EXISTS explorer_book_receipt567(account TEXT NOT NULL,operation TEXT NOT NULL,role INTEGER NOT NULL,book INTEGER NOT NULL,slot INTEGER NOT NULL,item INTEGER NOT NULL,PRIMARY KEY(account,operation));`

type AdventureBookState567 struct{ Items, Groups []uint32 }

func ensureAdventureBooks567(ctx context.Context, tx *sql.Tx, account string) error {
	if _, e := tx.ExecContext(ctx, adventureBookSchema567); e != nil {
		return e
	}
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM explorer_book_owner567 WHERE account=?)", account).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return nil
	}
	old, e := legacyAccountOwner(ctx, tx, account)
	if e != nil {
		return e
	}
	if old != 0 {
		for _, v := range [][2]string{{"legacy_account_explorer_collection_item", "INSERT OR IGNORE INTO explorer_book_item567 SELECT ?,book,item FROM legacy_account_explorer_collection_item WHERE account_id=?"}, {"legacy_account_explorer_collection_group", "INSERT OR IGNORE INTO explorer_book_group567 SELECT ?,book,group_id FROM legacy_account_explorer_collection_group WHERE account_id=?"}, {"legacy_account_explorer_collection_receipt", "INSERT OR IGNORE INTO explorer_book_receipt567 SELECT ?,operation,character_id,book,slot,item FROM legacy_account_explorer_collection_receipt WHERE account_id=?"}} {
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name=?)", v[0]).Scan(&exists); e != nil {
				return e
			}
			if exists {
				if _, e = tx.ExecContext(ctx, v[1], account, old); e != nil {
					return e
				}
			}
		}
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO explorer_book_owner567 VALUES(?,?)", account, old)
	return e
}
func readAdventureBook567(ctx context.Context, tx *sql.Tx, account string, book uint32) (AdventureBookState567, error) {
	var out AdventureBookState567
	for _, v := range []struct {
		q   string
		dst *[]uint32
	}{{"SELECT item FROM explorer_book_item567 WHERE account=? AND book=? ORDER BY item", &out.Items}, {"SELECT group_id FROM explorer_book_group567 WHERE account=? AND book=? ORDER BY group_id", &out.Groups}} {
		rows, e := tx.QueryContext(ctx, v.q, account, book)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var x uint32
			if e = rows.Scan(&x); e != nil {
				rows.Close()
				return out, e
			}
			*v.dst = append(*v.dst, x)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
func (s *Store) AdventureBooks567(ctx context.Context, role int64) ([2]AdventureBookState567, error) {
	var out [2]AdventureBookState567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if e = ensureAdventureBooks567(ctx, tx, a); e != nil {
		return out, e
	}
	for i := range out {
		out[i], e = readAdventureBook567(ctx, tx, a, uint32(i))
		if e != nil {
			return out, e
		}
	}
	return out, tx.Commit()
}
func (s *Store) RegisterAdventureBook567(ctx context.Context, role int64, book uint32, slot uint16, key, source string, r *catalog.AdventureBooks567, lookup func(uint32) (catalog.Item, bool)) (item uint32, err error) {
	if r == nil || lookup == nil || book > 1 || role <= 0 || slot < 9 || slot > 360 || key == "" {
		return 0, fmt.Errorf("invalid adventure book request")
	}
	if e := s.OpenAdventureCollection(ctx); e != nil {
		return 0, e
	}
	if e := s.OpenMail(ctx); e != nil {
		return 0, e
	}
	if e := s.openMailAssets(ctx); e != nil {
		return 0, e
	}
	items, e := s.Items(ctx, role)
	if e != nil {
		return 0, e
	}
	var src Item
	for _, v := range items {
		if v.Space == 0 && v.Slot == slot {
			src = v
			break
		}
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, role)
	if e != nil {
		return 0, e
	}
	if e = ensureAdventureBooks567(ctx, tx, a); e != nil {
		return 0, e
	}
	var rr int64
	var bb uint32
	var ss uint16
	e = tx.QueryRowContext(ctx, "SELECT role,book,slot,item FROM explorer_book_receipt567 WHERE account=? AND operation=?", a, key).Scan(&rr, &bb, &ss, &item)
	if e == nil {
		if rr != role || bb != book || ss != slot {
			return 0, fmt.Errorf("conflicting book request")
		}
		return item, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return 0, e
	}
	if src.Template == 0 {
		return 0, fmt.Errorf("book source absent")
	}
	def, ok := lookup(src.Template)
	if !ok {
		return 0, fmt.Errorf("unknown book source")
	}
	if (book == 1 && (src.ID <= 0 || def.Stackable || slot > 64)) || (book == 0 && (!def.Stackable || src.Quantity == 0 || slot < 65)) {
		return 0, fmt.Errorf("ineligible book source")
	}
	item, ok = r.Books[book].Resolve(src.Template)
	if !ok {
		return 0, fmt.Errorf("item not in book")
	}
	state, e := readAdventureBook567(ctx, tx, a, book)
	if e != nil {
		return 0, e
	}
	owned := map[uint32]bool{}
	for _, v := range state.Items {
		owned[v] = true
	}
	complete := map[uint32]bool{}
	for _, v := range state.Groups {
		complete[v] = true
	}
	if !owned[item] {
		owned[item] = true
		for _, g := range r.Books[book].Groups {
			n := 0
			includes := false
			for _, v := range g.Items {
				if v == item {
					includes = true
				}
				if owned[v] {
					n++
				}
			}
			if !includes || complete[g.ID] || n < g.Need {
				continue
			}
			// All completed group rewards are resolved before committing the source.
			// Type 2 is a native group state reward; type 1 needs a separate verified grant path.
			var attachments []MailAttachment
			for _, rw := range g.Rewards {
				if rw.Type == 2 {
					continue
				}
				if rw.Type != 0 {
					return 0, fmt.Errorf("unsupported collection reward %d", rw.Type)
				}
				d, ok := lookup(rw.ID)
				if !ok || !d.Stackable || rw.Count == 0 || rw.Count > catalog.EffectiveStackLimit(d.StackLimit) {
					return 0, fmt.Errorf("unresolved collection award %d", rw.ID)
				}
				if _, _, ok := StackableSlotRange(d.Kind); !ok {
					return 0, fmt.Errorf("unsupported collection award kind")
				}
				attachments = append(attachments, MailAttachment{Template: rw.ID, Count: rw.Count, Kind: d.Kind, StackLimit: d.StackLimit})
			}
			if len(attachments) > 0 {
				var mails int
				if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM mail_text_v106 WHERE recipient_id=? AND state<>0", role).Scan(&mails); e != nil {
					return 0, e
				}
				if mails+len(attachments) > 255 {
					return 0, fmt.Errorf("mailbox full")
				}
				for j, v := range attachments {
					payload, e := json.Marshal(MailAssets{Items: []MailAttachment{v}})
					if e != nil {
						return 0, e
					}
					var mailID int64
					e = tx.QueryRowContext(ctx, "INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'冒险团','冒险图鉴奖励',?,1,?) RETURNING id", role, time.Now().Unix(), fmt.Sprintf("explorerbook:%s:%d:%d:%d", a, book, g.ID, j)).Scan(&mailID)
					if e != nil {
						return 0, e
					}
					if _, e = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", mailID, string(payload)); e != nil {
						return 0, e
					}
				}
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_book_group567 VALUES(?,?,?)", a, book, g.ID); e != nil {
				return 0, e
			}
		}
		// Never consume a source already registered by this account.
		if r.Consume {
			if book == 1 {
				if e = removeDisjointSource(ctx, tx, role, src); e != nil {
					return 0, e
				}
			} else {
				res, e := tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=? AND quantity=? AND quantity>0", role, slot, src.Template, src.Quantity)
				if e != nil {
					return 0, e
				}
				n, e := res.RowsAffected()
				if e != nil || n != 1 {
					return 0, fmt.Errorf("stale book source")
				}
				if _, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND quantity=0", role, slot); e != nil {
					return 0, e
				}
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_book_item567 VALUES(?,?,?)", a, book, item); e != nil {
			return 0, e
		}
	}
	// Retain the proven legacy equipment registration marker for quest 21651.
	if book == 1 {
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO adventure_collection(character_id,source,space,kind,template) VALUES(?,?,1,0,?)", role, source, item); e != nil {
			return 0, e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO explorer_book_receipt567 VALUES(?,?,?,?,?,?)", a, key, role, book, slot, item); e != nil {
		return 0, e
	}
	return item, tx.Commit()
}
