package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"time"
)

const titleBookSeed567 = `CREATE TABLE IF NOT EXISTS title_book_seed_567(source TEXT PRIMARY KEY,count INTEGER NOT NULL)`

// Preserve one original instance and its full stored state; titlebook space is
// not an ordinary bag, equipment, fame, mail or armory slot.
func (s *Store) RestoreTitleBook567(ctx context.Context, r catalog.TitleBookRules567, lookup func(uint32) (catalog.Item, bool)) (int, error) {
	if r.Source == "" || len(r.ItemSlots) == 0 || lookup == nil {
		return 0, fmt.Errorf("missing titlebook source")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, titleBookSeed567); e != nil {
		return 0, e
	}
	var n int
	e = tx.QueryRowContext(ctx, "SELECT count FROM title_book_seed_567 WHERE source=?", r.Source).Scan(&n)
	if e == nil {
		return n, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return 0, e
	}
	var prior int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM title_book_seed_567").Scan(&prior); e != nil || prior != 0 {
		return 0, fmt.Errorf("titlebook source changed")
	}
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character_item')").Scan(&has); e != nil {
		return 0, e
	}
	if has {
		rows, e := tx.QueryContext(ctx, `SELECT l.instance_id,l.character_id,l.item_id,l.slot,l.state,length(l.sockets),length(l.auxiliary),length(l.fusion) FROM legacy_character_item l JOIN characters c ON l.character_id=c.id WHERE l.space=100 AND c.account='local-stage1' ORDER BY l.instance_id`)
		if e != nil {
			return 0, e
		}
		type row struct {
			id, owner            int64
			template             uint32
			slot                 uint16
			state                []byte
			sockets, aux, fusion sql.NullInt64
		}
		var all []row
		for rows.Next() {
			var x row
			if e = rows.Scan(&x.id, &x.owner, &x.template, &x.slot, &x.state, &x.sockets, &x.aux, &x.fusion); e != nil {
				rows.Close()
				return 0, e
			}
			all = append(all, x)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return 0, e
		}
		for _, x := range all {
			def, ok := lookup(x.template)
			if !ok || def.Kind != "[title name]" || !r.Allows(x.template, x.slot) || x.id <= 0 || len(x.state) != 212 || binary.LittleEndian.Uint32(x.state[2:]) != x.template || x.sockets.Int64 != 0 || x.aux.Int64 != 0 || x.fusion.Int64 != 0 {
				return 0, fmt.Errorf("unmapped original title/book state")
			}
			var existingID int64
			var existingOwner int64
			var template uint32
			var origin string
			key := fmt.Sprintf("csharp-migration:%d", x.id)
			e = tx.QueryRowContext(ctx, "SELECT id,character_id,template,origin FROM items WHERE id=? OR origin=?", x.id, key).Scan(&existingID, &existingOwner, &template, &origin)
			if e == nil {
				if existingID != x.id || existingOwner != x.owner || template != x.template || origin != key {
					return 0, fmt.Errorf("original title instance collision")
				}
				continue
			}
			if e != sql.ErrNoRows {
				return 0, e
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO items(id,character_id,space,slot,template,durability,origin) VALUES(?,?,100,?,?,?,?)", x.id, x.owner, x.slot, x.template, binary.LittleEndian.Uint16(x.state[11:13]), key); e != nil {
				return 0, e
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", x.id, x.owner, x.state, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
				return 0, e
			}
		}
		n = len(all)
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO title_book_seed_567(source,count) VALUES(?,?)", r.Source, n); e != nil {
		return 0, e
	}
	return n, tx.Commit()
}
func (s *Store) TitleBookItems567(ctx context.Context, role int64, r catalog.TitleBookRules567) ([]Item, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT i.id,i.slot,i.template,i.durability,g.state,i.origin LIKE 'csharp-migration:%' FROM items i JOIN characters c ON c.id=i.character_id LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id WHERE c.id=? AND c.account='local-stage1' AND i.space=100 ORDER BY i.slot`, role)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var i Item
		i.Space = 100
		if e = rows.Scan(&i.ID, &i.Slot, &i.Template, &i.Durability, &i.State, &i.LegacyImported); e != nil {
			return nil, e
		}
		if !r.Allows(i.Template, i.Slot) || len(i.State) != 0 && len(i.State) != 212 {
			return nil, fmt.Errorf("invalid saved titlebook item")
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

type TitleBookMove567 struct {
	Space    byte
	Slot     uint16
	Owner    uint32
	BookSlot uint16
	Into     bool
}

// Move an actual item row (and its keyed growth, options and ownership) rather than synthesizing another title.
func (s *Store) MoveTitleBook567(ctx context.Context, role int64, req TitleBookMove567, r catalog.TitleBookRules567, lookup func(uint32) (catalog.Item, bool)) (Item, error) {
	var i Item
	if lookup == nil || !r.ValidSlot(req.BookSlot) || req.Space != 0 && req.Space != 3 || req.Space == 0 && (req.Slot < 9 || req.Into && req.Slot > 64) || req.Space == 3 && req.Slot != 13 {
		return i, fmt.Errorf("invalid title move")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return i, e
	}
	defer tx.Rollback()
	var owns bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')", role).Scan(&owns); e != nil || !owns {
		return i, fmt.Errorf("invalid title owner")
	}
	from, fs, to, ts := byte(100), req.BookSlot, req.Space, req.Slot
	if req.Into {
		from, fs, to, ts = req.Space, req.Slot, 100, req.BookSlot
	}
	e = tx.QueryRowContext(ctx, `SELECT i.id,i.template,i.durability,g.state,i.origin LIKE 'csharp-migration:%' FROM items i LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id WHERE i.character_id=? AND i.space=? AND i.slot=?`, role, from, fs).Scan(&i.ID, &i.Template, &i.Durability, &i.State, &i.LegacyImported)
	if e != nil {
		return i, e
	}
	if req.Owner != 0 && int64(req.Owner) != role && req.Owner != i.Template {
		return i, fmt.Errorf("stale title owner")
	}
	def, ok := lookup(i.Template)
	if !ok || def.Kind != "[title name]" || !r.Allows(i.Template, req.BookSlot) || len(i.State) != 0 && len(i.State) != 212 {
		return i, fmt.Errorf("title does not belong in selected book slot")
	}
	if to == 0 {
		if ts > 64 || checkInventoryDestination(ctx, tx, role, ts) != nil {
			ts = 0
			for slot := uint16(9); slot <= 64; slot++ {
				if checkInventoryDestination(ctx, tx, role, slot) != nil {
					continue
				}
				_, occupied, e := bagItem(ctx, tx, role, slot)
				if e != nil {
					return i, e
				}
				if !occupied {
					ts = slot
					break
				}
			}
			if ts == 0 {
				return i, fmt.Errorf("title bag is full")
			}
		}
		if _, occupied, e := bagItem(ctx, tx, role, ts); e != nil || occupied {
			return i, fmt.Errorf("title bag destination occupied")
		}
	} else {
		var occupied int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE character_id=? AND space=? AND slot=?", role, to, ts).Scan(&occupied); e != nil || occupied != 0 {
			return i, fmt.Errorf("title destination occupied")
		}
	}
	if to == 100 {
		var duplicates int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE character_id=? AND space=100 AND template=?", role, i.Template).Scan(&duplicates); e != nil || duplicates != 0 {
			return i, fmt.Errorf("duplicate book title")
		}
	}
	result, e := tx.ExecContext(ctx, "UPDATE items SET space=?,slot=? WHERE character_id=? AND id=? AND space=? AND slot=?", to, ts, role, i.ID, from, fs)
	if e != nil {
		return i, e
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return i, fmt.Errorf("title relocation race")
	}
	if len(i.State) == 212 {
		binary.LittleEndian.PutUint16(i.State, ts)
		if _, e = tx.ExecContext(ctx, "UPDATE item_growth SET state=?,updated_at=? WHERE item_id=? AND character_id=?", i.State, time.Now().UTC().Format(time.RFC3339Nano), i.ID, role); e != nil {
			return i, e
		}
	}
	i.Space, i.Slot = to, ts
	return i, tx.Commit()
}
