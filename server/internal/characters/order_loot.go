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
 CREATE INDEX IF NOT EXISTS order_unclaimed ON order_ground(character_id, destination);`)
	return err
}

// Keep only the qualifying grade-8 drops tagged until pickup or mail recovery.
// Older records, other dungeons and GM attachments carry no event metadata.
type orderGroundItem struct {
	MailAttachment
	RoadSearch bool `json:",omitempty"`
}

func (s *Store) RecordOrderDrops(ctx context.Context, role int64, run string, first uint32, items []MailAttachment, road ...*catalog.PrimevalRoad) error {
	if role <= 0 || run == "" || first == 0 || len(items) == 0 || len(items) > 255 || uint64(first)+uint64(len(items)) > 1<<32 {
		return fmt.Errorf("invalid order drop identity")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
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
