package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

// Persist the actual boss roll before it becomes visible. A ground object
// can be picked up or recovered on exit. The transaction that claims it also
// has to commit its destination, so an interrupted delivery is retryable.
func (s *Store) openOrderLoot(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS order_ground(
 character_id INTEGER NOT NULL, run TEXT NOT NULL, object INTEGER NOT NULL,
 payload TEXT NOT NULL, destination INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(character_id,run,object));
 CREATE INDEX IF NOT EXISTS order_unclaimed ON order_ground(character_id, destination);
 CREATE TABLE IF NOT EXISTS order_omen_progress(character_id INTEGER PRIMARY KEY,coupon1 INTEGER NOT NULL,coupon2 INTEGER NOT NULL,coupon3 INTEGER NOT NULL,coupon4 INTEGER NOT NULL, clears INTEGER NOT NULL,first_obtained INTEGER NOT NULL);`)
	return err
}

// Keep only the qualifying grade-8 drops tagged until pickup or mail recovery.
// Older records, other dungeons and GM attachments carry no event metadata.
type orderGroundItem struct {
	MailAttachment
	RoadSearch bool `json:",omitempty"`
}

func (s *Store) RecordOrderDrops(ctx context.Context, role int64, run string, first uint32, items []MailAttachment, road ...*catalog.PrimevalRoad) error {
	return s.recordOrderDrops(ctx, role, run, first, items, nil, nil, road...)
}
func (s *Store) RecordOrderOmenDrops(ctx context.Context, role int64, run string, first uint32, items []MailAttachment, omen *catalog.OrderOmenDecision) ([]Item, error) {
	var grants []Item
	err := s.recordOrderDrops(ctx, role, run, first, items, omen, &grants)
	if err != nil {
		return nil, err
	}
	return grants, nil
}
func (s *Store) recordOrderDrops(ctx context.Context, role int64, run string, first uint32, items []MailAttachment, omen *catalog.OrderOmenDecision, grants *[]Item, road ...*catalog.PrimevalRoad) error {
	if role <= 0 || run == "" || first == 0 || len(items) == 0 || len(items) > 255 || uint64(first)+uint64(len(items)) > 1<<32 {
		return fmt.Errorf("invalid order drop identity")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if omen != nil {
		before, err := loadOrderOmen(ctx, tx, role)
		if err != nil {
			return err
		}
		if before != omen.Before || omen.After.Clears != before.Clears+1 ||
			(omen.Rewards != [4]uint32{} && (omen.Rewards != before.Held || omen.After.Held != [4]uint32{})) {
			return fmt.Errorf("stale order omen")
		}
		h := omen.After.Held
		_, err = tx.ExecContext(ctx, `INSERT INTO order_omen_progress(character_id,coupon1,coupon2,coupon3,coupon4,clears,first_obtained) VALUES(?,?,?,?,?,?,?) ON CONFLICT(character_id) DO UPDATE SET coupon1=excluded.coupon1,coupon2=excluded.coupon2,coupon3=excluded.coupon3,coupon4=excluded.coupon4,clears=excluded.clears,first_obtained=excluded.first_obtained`, role, h[0], h[1], h[2], h[3], omen.After.Clears, omen.After.First)
		if err != nil {
			return err
		}
	}
	for n, a := range items {
		if a.Template == 0 || a.Count == 0 || a.Avatar || a.Space != 0 || a.Equipment && a.Count != 1 {
			return fmt.Errorf("invalid order reward")
		}
		if !a.Equipment {
			if _, _, ok := StackableSlotRange(a.Kind); !ok || a.StackLimit > 0 && a.Count > a.StackLimit {
				return fmt.Errorf("unsupported order stack %d", a.Template)
			}
		}
		ground := orderGroundItem{MailAttachment: a}
		if a.Equipment && s.roadSearch != nil && len(road) == 1 && road[0] == s.roadSearch {
			ground.RoadSearch = s.roadSearch.Loot.SearchEquipment(a.Template)
		}
		b, err := json.Marshal(ground)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO order_ground(character_id,run,object,payload) VALUES(?,?,?,?)`, role, run, first+uint32(n), string(b))
		if err != nil {
			return err
		}
	}
	if omen != nil {
		used, err := usedBagSlots(ctx, tx, role)
		if err != nil {
			return err
		}
		for n, id := range omen.Rewards {
			if id == 0 {
				continue
			}
			a := MailAttachment{Template: id, Kind: "[booster]", Count: 1, StackLimit: 1}
			payload, err := json.Marshal(orderGroundItem{MailAttachment: a})
			if err != nil {
				return err
			}
			object := first + uint32(len(items)) + uint32(n)
			if object < first {
				return fmt.Errorf("omen receipt overflow")
			}
			var dest int
			lo, hi, _ := StackableSlotRange(a.Kind)
			item, err := placeStackable(ctx, tx, role, id, 1, 1, lo, hi, used)
			if err == nil {
				dest = 1
				*grants = append(*grants, item)
			} else if err.Error() != "consumable bag full" {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO order_ground(character_id,run,object,payload,destination) VALUES(?,?,?,?,?)`, role, run, object, string(payload), dest)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// MailOrderDrops transfers ownership of each remaining object to a single
// system mail atomically. The CN inbox displays up to 100 attachments.
// The next visit to the mailbox can drain any backlog after a claim.
func (s *Store) MailOrderDrops(ctx context.Context, role int64, run string) (int, int, error) {
	if role <= 0 {
		return 0, 0, fmt.Errorf("missing order mail recipient")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	var pending int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM order_ground WHERE character_id=? AND destination=0 AND (run=? OR ?='')`, role, run, run).Scan(&pending); err != nil {
		return 0, 0, err
	}
	if pending == 0 {
		return 0, 0, nil
	}
	available, err := pendingCNMail(ctx, tx, role, true)
	if err != nil {
		return 0, pending, err
	}
	sent := min(CNMailLimit-len(available), pending)
	if sent == 0 {
		return 0, pending, nil
	}
	now := time.Now().Unix()
	for i := 0; i < sent; i++ {
		var payload, key string
		var object uint32
		err = tx.QueryRowContext(ctx, `UPDATE order_ground SET destination=2 WHERE rowid=(
  SELECT rowid FROM order_ground WHERE character_id=? AND destination=0 AND (run=? OR ?='') ORDER BY rowid LIMIT 1)
  AND destination=0 RETURNING run,object,payload`, role, run, run).Scan(&key, &object, &payload)
		if err != nil {
			return 0, pending, err
		}
		var ground orderGroundItem
		if err = json.Unmarshal([]byte(payload), &ground); err != nil {
			return 0, pending, err
		}
		item := ground.MailAttachment
		if !(CNMail{Attachment: item}).Supported() {
			return 0, pending, fmt.Errorf("unsupported order mail item %d", item.Template)
		}
		raw, err := json.Marshal(MailAssets{Items: []MailAttachment{item}})
		if err != nil {
			return 0, pending, err
		}
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
  VALUES(0,?,'地下城系统','请领取本次通关未拾取的道具。',?,1,?) RETURNING id`, role, now, fmt.Sprintf("order:%d:%s:%d", role, key, object)).Scan(&id)
		if err != nil {
			return 0, pending, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)`, id, string(raw)); err != nil {
			return 0, pending, err
		}
		if err = s.creditRoadEquipment(ctx, tx, role, ground); err != nil {
			return 0, pending, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, pending, err
	}
	return sent, pending - sent, nil
}

func (s *Store) CollectOrderDrop(ctx context.Context, role int64, run string, object uint32) (Item, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	var payload string
	err = tx.QueryRowContext(ctx, `UPDATE order_ground SET destination=1 WHERE character_id=? AND run=? AND object=? AND destination=0 RETURNING payload`, role, run, object).Scan(&payload)
	if err != nil {
		return Item{}, err
	}
	var ground orderGroundItem
	if json.Unmarshal([]byte(payload), &ground) != nil || ground.Template == 0 || ground.Count == 0 {
		return Item{}, fmt.Errorf("invalid order object")
	}
	a := ground.MailAttachment
	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return Item{}, err
	}
	var item Item
	if a.Equipment {
		item, err = placeEquipment(ctx, tx, role, a.Template, a.Durability, fmt.Sprintf("order:%d:%s:%d", role, run, object), used)
	} else {
		lo, hi, ok := StackableSlotRange(a.Kind)
		if !ok {
			return Item{}, fmt.Errorf("unknown order reward page")
		}
		item, err = placeStackable(ctx, tx, role, a.Template, a.Count, a.StackLimit, lo, hi, used)
	}
	if err != nil {
		return Item{}, err
	}
	if err = s.creditRoadEquipment(ctx, tx, role, ground); err != nil {
		return Item{}, err
	}
	return item, tx.Commit()
}

// RecoverOrderDrops deposits uncollected boss loot directly on clients
// without mail support. Failed deliveries stay pending for the next login.
// An empty run is only used on login to recover interrupted runs.
func (s *Store) RecoverOrderDrops(ctx context.Context, role int64, run string) (sent, pending int, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT run, object FROM order_ground
 WHERE character_id=? AND destination=0 AND (run=? OR ?='') ORDER BY rowid`, role, run, run)
	if err != nil {
		return 0, 0, err
	}
	type key struct {
		run    string
		object uint32
	}
	var todo []key
	for rows.Next() {
		var k key
		if err = rows.Scan(&k.run, &k.object); err != nil {
			rows.Close()
			return 0, 0, err
		}
		todo = append(todo, k)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, 0, err
	}
	for _, k := range todo {
		if _, e := s.CollectOrderDrop(ctx, role, k.run, k.object); e == nil {
			sent++
		} else if e != sql.ErrNoRows {
			pending++
			if err == nil {
				err = e
			}
		}
	}
	return sent, pending, err
}

type orderOmenQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadOrderOmen(ctx context.Context, q orderOmenQuerier, role int64) (catalog.OrderOmenProgress, error) {
	var p catalog.OrderOmenProgress
	err := q.QueryRowContext(ctx, `SELECT coupon1,coupon2,coupon3,coupon4,clears,first_obtained FROM order_omen_progress WHERE character_id=?`, role).Scan(&p.Held[0], &p.Held[1], &p.Held[2], &p.Held[3], &p.Clears, &p.First)
	if err != sql.ErrNoRows {
		return p, err
	}
	var exists int
	if err = q.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_character_endkeeper_progress'`).Scan(&exists); err != nil {
		return p, err
	}
	if exists == 0 {
		return p, nil
	}
	err = q.QueryRowContext(ctx, `SELECT coupon1,coupon2,coupon3,coupon4,free_entry_clears,first_omen_obtained FROM legacy_character_endkeeper_progress WHERE character_id=?`, role).Scan(&p.Held[0], &p.Held[1], &p.Held[2], &p.Held[3], &p.Clears, &p.First)
	if err == sql.ErrNoRows {
		err = nil
	}
	return p, err
}
func (s *Store) LoadOrderOmen(ctx context.Context, role int64) (catalog.OrderOmenProgress, error) {
	return loadOrderOmen(ctx, s.db, role)
}
