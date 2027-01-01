package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

const MarriageRoomTown uint32 = 101
const MarriageCoupleDungeon uint32 = 3541
const MarriageTicket uint32 = 10002609
const MarriageTicketDaily uint32 = 3

type MarriageRelation struct {
	ID, First, Second int64
	State, Ring       byte
	MarriedAt         int64
	Love              uint32
}

func (r MarriageRelation) Partner(role int64) int64 {
	if r.First == role {
		return r.Second
	}
	if r.Second == role {
		return r.First
	}
	return 0
}

type MarriageFurniture struct {
	Position uint16
	Item     uint32
}
type MarriageStored struct {
	Slot        uint16
	Item, Count uint32
}
type MarriageTree struct {
	Index   uint32
	Expires int64
	Growth  uint32
	Waters  byte
}
type MarriageHome struct {
	Room    []MarriageFurniture
	Storage []MarriageStored
	Tree    MarriageTree
}

const marriageSchema = `CREATE TABLE IF NOT EXISTS wedding_couple(couple_id INTEGER PRIMARY KEY AUTOINCREMENT,first_character INTEGER NOT NULL,second_character INTEGER NOT NULL,state INTEGER NOT NULL CHECK(state IN(1,4)),ring_level INTEGER NOT NULL CHECK(ring_level BETWEEN 0 AND 5),created_at INTEGER NOT NULL,married_at INTEGER NOT NULL DEFAULT 0,CHECK(first_character<>second_character));
CREATE TABLE IF NOT EXISTS wedding_couple_member(character_id INTEGER PRIMARY KEY,couple_id INTEGER NOT NULL,love_points INTEGER NOT NULL DEFAULT 0,love_day TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS wedding_room_item(couple_id INTEGER NOT NULL,position INTEGER NOT NULL,item_id INTEGER NOT NULL,PRIMARY KEY(couple_id,position));
CREATE TABLE IF NOT EXISTS wedding_room_storage(couple_id INTEGER NOT NULL,slot INTEGER NOT NULL,item_id INTEGER NOT NULL,count INTEGER NOT NULL,PRIMARY KEY(couple_id,slot));
CREATE TABLE IF NOT EXISTS wedding_room_tree(couple_id INTEGER PRIMARY KEY,tree INTEGER NOT NULL,expires_at INTEGER NOT NULL,growth INTEGER NOT NULL,water_day TEXT NOT NULL,waterings INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS wedding_member_daily_supply(character_id INTEGER PRIMARY KEY,supply_day TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS wedding_replay(character_id INTEGER NOT NULL,op_key TEXT NOT NULL,identity BLOB NOT NULL,PRIMARY KEY(character_id,op_key));`

func (s *Store) OpenMarriage(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, marriageSchema)
	return e
}

type marriageQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func marriageRelation(ctx context.Context, q marriageQuery, role int64) (MarriageRelation, error) {
	var r MarriageRelation
	e := q.QueryRowContext(ctx, `SELECT c.couple_id,c.first_character,c.second_character,c.state,c.ring_level,c.married_at,m.love_points FROM wedding_couple c JOIN wedding_couple_member m USING(couple_id) JOIN characters me ON me.id=m.character_id JOIN characters one ON one.id=c.first_character JOIN characters two ON two.id=c.second_character WHERE m.character_id=? AND me.account=one.account AND me.account=two.account AND me.account<>'' AND me.account NOT LIKE 'deleted:%'`, role).Scan(&r.ID, &r.First, &r.Second, &r.State, &r.Ring, &r.MarriedAt, &r.Love)
	if e == sql.ErrNoRows {
		return MarriageRelation{}, nil
	}
	return r, e
}
func (s *Store) Marriage(ctx context.Context, role int64) (MarriageRelation, error) {
	return marriageRelation(ctx, s.db, role)
}
func marriageReplay(ctx context.Context, tx *sql.Tx, role int64, key string, identity []byte) (bool, error) {
	if key == "" || len(key) > 160 || len(identity) == 0 {
		return false, fmt.Errorf("invalid wedding receipt")
	}
	h := sha256.Sum256(identity)
	var old []byte
	e := tx.QueryRowContext(ctx, "SELECT identity FROM wedding_replay WHERE character_id=? AND op_key=?", role, key).Scan(&old)
	if e == sql.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if !bytes.Equal(old, h[:]) {
		return false, fmt.Errorf("wedding receipt conflict")
	}
	return true, nil
}
func saveMarriageReceipt(ctx context.Context, tx *sql.Tx, role int64, key string, identity []byte) error {
	h := sha256.Sum256(identity)
	_, e := tx.ExecContext(ctx, "INSERT INTO wedding_replay VALUES(?,?,?)", role, key, h[:])
	return e
}
func married(ctx context.Context, tx *sql.Tx, role int64) (MarriageRelation, error) {
	r, e := marriageRelation(ctx, tx, role)
	if e != nil {
		return r, e
	}
	if r.State != 4 {
		return r, fmt.Errorf("not married")
	}
	return r, nil
}
func (s *Store) ChangeMarriage(ctx context.Context, self, target int64, op byte, rules *catalog.MarriageRules, now time.Time, key string, identity []byte) error {
	if self <= 0 || target <= 0 || self == target || rules == nil {
		return fmt.Errorf("invalid wedding operation")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ok, e := marriageReplay(ctx, tx, self, key, identity); e != nil || ok {
		return e
	}
	// Offline auto-accept is limited to characters owned by this same local account.
	var accountA, accountB string
	var levelA, levelB byte
	if e = tx.QueryRowContext(ctx, "SELECT account,level FROM characters WHERE id=?", self).Scan(&accountA, &levelA); e != nil {
		return e
	}
	if e = tx.QueryRowContext(ctx, "SELECT account,level FROM characters WHERE id=?", target).Scan(&accountB, &levelB); e != nil {
		return e
	}
	if accountA == "" || accountA != accountB || levelA < rules.MinimumLevel || levelB < rules.MinimumLevel {
		return fmt.Errorf("marriage requires two eligible characters on the same account")
	}
	own, e := marriageRelation(ctx, tx, self)
	if e != nil {
		return e
	}
	other, e := marriageRelation(ctx, tx, target)
	if e != nil {
		return e
	}
	// A paid ceremony reservation may not be bypassed by the old direct
	// offline marriage or divorce path. Cancel/refund via its own transaction.
	if own.ID != 0 && op != 1 {
		var bookingTable bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='wedding_booking_567')").Scan(&bookingTable); e != nil {
			return e
		}
		if bookingTable {
			var active bool
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM wedding_booking_567 WHERE couple_id=? AND state IN (0,1))", own.ID).Scan(&active); e != nil {
				return e
			}
			if active {
				return fmt.Errorf("ceremony must be resolved first")
			}
		}
	}
	switch op {
	case 1:
		if own.ID != 0 || other.ID != 0 {
			return fmt.Errorf("already in a relationship")
		}
		var id int64
		if e = tx.QueryRowContext(ctx, "INSERT INTO wedding_couple(first_character,second_character,state,ring_level,created_at,married_at) VALUES(?,?,1,0,?,0) RETURNING couple_id", self, target, now.Unix()).Scan(&id); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO wedding_couple_member(character_id,couple_id) VALUES(?,?),(?,?)", self, id, target, id); e != nil {
			return e
		}
	case 2:
		if own.State != 1 || own.Partner(self) != target || own.ID != other.ID {
			return fmt.Errorf("engagement absent")
		}
		if _, e = tx.ExecContext(ctx, "UPDATE wedding_couple SET state=4,married_at=? WHERE couple_id=? AND state=1", now.Unix(), own.ID); e != nil {
			return e
		}
	case 5, 6, 7:
		if own.ID == 0 || own.ID != other.ID || own.Partner(self) != target || op == 5 && own.State != 1 || op != 5 && own.State != 4 {
			return fmt.Errorf("invalid divorce/engagement cancellation")
		}
		for _, t := range []string{"wedding_room_item", "wedding_room_storage", "wedding_room_tree", "wedding_couple_member", "wedding_couple"} {
			if _, e = tx.ExecContext(ctx, "DELETE FROM "+t+" WHERE couple_id=?", own.ID); e != nil {
				return e
			}
		}
	default:
		return fmt.Errorf("unsupported wedding operation")
	}
	if e = saveMarriageReceipt(ctx, tx, self, key, identity); e != nil {
		return e
	}
	return tx.Commit()
}
func consumeMarriageStack(ctx context.Context, tx *sql.Tx, role int64, slot uint16, template, count uint32) error {
	if count == 0 {
		return fmt.Errorf("invalid wedding item count")
	}
	res, e := tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=quantity-? WHERE character_id=? AND slot=? AND template=? AND quantity>=?", count, role, slot, template, count)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("wedding item absent")
	}
	_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND quantity=0", role, slot)
	return e
}
func (s *Store) MarriageRing(ctx context.Context, role int64, slot uint16, next byte, rules *catalog.MarriageRules, key string, identity []byte) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ok, e := marriageReplay(ctx, tx, role, key, identity); e != nil || ok {
		return e
	}
	r, e := married(ctx, tx, role)
	if e != nil {
		return e
	}
	cost, ok := rules.RingTickets[next]
	if !ok || next != r.Ring+1 {
		return fmt.Errorf("invalid next wedding ring tier")
	}
	if e = consumeMarriageStack(ctx, tx, role, slot, cost.Item, cost.Count); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE wedding_couple SET ring_level=? WHERE couple_id=? AND state=4 AND ring_level=?", next, r.ID, r.Ring); e != nil {
		return e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, identity); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) MarriageLove(ctx context.Context, role int64, slot uint16, rules *catalog.MarriageRules, key string, identity []byte) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ok, e := marriageReplay(ctx, tx, role, key, identity); e != nil || ok {
		return e
	}
	r, e := married(ctx, tx, role)
	if e != nil {
		return e
	}
	var item uint32
	if e = tx.QueryRowContext(ctx, "SELECT template FROM stackable_items WHERE character_id=? AND slot=?", role, slot).Scan(&item); e != nil {
		return e
	}
	points := rules.LoveItems[item]
	if points == 0 || uint64(r.Love)+uint64(points) > uint64(rules.MaxLove) {
		return fmt.Errorf("invalid love point item or limit")
	}
	if e = consumeMarriageStack(ctx, tx, role, slot, item, 1); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE wedding_couple_member SET love_points=love_points+? WHERE character_id=?", points, role); e != nil {
		return e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, identity); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) MarriageDaily(ctx context.Context, role int64, rules *catalog.MarriageRules, day string) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	r, e := marriageRelation(ctx, tx, role)
	if e != nil {
		return e
	}
	if r.ID == 0 {
		return nil
	}
	if _, e = tx.ExecContext(ctx, "UPDATE wedding_couple_member SET love_points=min(love_points+?,?),love_day=? WHERE character_id=? AND love_day<?", rules.DailyLove, rules.MaxLove, day, role, day); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) MarriageHome(ctx context.Context, role int64, day string) (MarriageHome, error) {
	var out MarriageHome
	r, e := s.Marriage(ctx, role)
	if e != nil || r.State != 4 {
		return out, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT position,item_id FROM wedding_room_item WHERE couple_id=? ORDER BY position", r.ID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var x MarriageFurniture
		if e = rows.Scan(&x.Position, &x.Item); e != nil {
			rows.Close()
			return out, e
		}
		out.Room = append(out.Room, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	rows, e = s.db.QueryContext(ctx, "SELECT slot,item_id,count FROM wedding_room_storage WHERE couple_id=? ORDER BY slot", r.ID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var x MarriageStored
		if e = rows.Scan(&x.Slot, &x.Item, &x.Count); e != nil {
			rows.Close()
			return out, e
		}
		out.Storage = append(out.Storage, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	var waterDay string
	e = s.db.QueryRowContext(ctx, "SELECT tree,expires_at,growth,waterings,water_day FROM wedding_room_tree WHERE couple_id=?", r.ID).Scan(&out.Tree.Index, &out.Tree.Expires, &out.Tree.Growth, &out.Tree.Waters, &waterDay)
	if e == sql.ErrNoRows {
		return out, nil
	}
	if waterDay != day {
		out.Tree.Waters = 0
	}
	return out, e
}

func (s *Store) MarriageTreeAction(ctx context.Context, role int64, op uint16, slot uint16, item uint32, now time.Time, day, key string, identity []byte, lookup func(uint32) (catalog.Item, bool), reward MarriageStored) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ok, e := marriageReplay(ctx, tx, role, key, identity); e != nil || ok {
		return e
	}
	r, e := married(ctx, tx, role)
	if e != nil {
		return e
	}
	var t MarriageTree
	var wd string
	e = tx.QueryRowContext(ctx, "SELECT tree,expires_at,growth,waterings,water_day FROM wedding_room_tree WHERE couple_id=?", r.ID).Scan(&t.Index, &t.Expires, &t.Growth, &t.Waters, &wd)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	if wd != day {
		t.Waters = 0
	}
	switch op {
	case 1042:
		if t.Index != 0 && t.Expires > now.Unix() {
			return fmt.Errorf("tree already planted")
		}
		idx := map[uint32]uint32{10002766: 1, 10002768: 2, 10002767: 3}[item]
		if idx == 0 {
			return fmt.Errorf("invalid wedding tree seed")
		}
		if e = consumeMarriageStack(ctx, tx, role, slot, item, 1); e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "INSERT OR REPLACE INTO wedding_room_tree VALUES(?,?,?,?,?,?)", r.ID, idx, now.Add(30*24*time.Hour).Unix(), 0, day, 0)
	case 1043:
		add := map[uint32]uint32{10002765: 10, 10002905: 20}[item]
		if add == 0 || t.Index == 0 || t.Expires <= now.Unix() || t.Growth >= 30 || t.Waters >= 2 {
			return fmt.Errorf("invalid wedding tree watering")
		}
		if e = consumeMarriageStack(ctx, tx, role, slot, item, 1); e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "UPDATE wedding_room_tree SET growth=?,water_day=?,waterings=? WHERE couple_id=?", min(30, t.Growth+add), day, t.Waters+1, r.ID)
	case 1044:
		if t.Index == 0 || t.Expires <= now.Unix() || t.Growth < 30 {
			return fmt.Errorf("wedding tree not harvestable")
		}
		if reward.Item == 0 || reward.Count == 0 || lookup == nil {
			return fmt.Errorf("wedding reward unavailable")
		}
		d, ok := lookup(reward.Item)
		if !ok || !d.Stackable {
			return fmt.Errorf("wedding reward absent from source")
		}
		lo, hi, ok := StackableSlotRange(d.Kind)
		if !ok {
			return fmt.Errorf("wedding reward bag kind")
		}
		used, err := usedBagSlots(ctx, tx, role)
		if err != nil {
			return err
		}
		if _, err = placeStackable(ctx, tx, role, d.ID, reward.Count, catalog.EffectiveStackLimit(d.StackLimit), lo, hi, used); err != nil {
			return err
		}
		_, e = tx.ExecContext(ctx, "DELETE FROM wedding_room_tree WHERE couple_id=?", r.ID)
	case 1045:
		if t.Index == 0 {
			return fmt.Errorf("wedding tree absent")
		}
		_, e = tx.ExecContext(ctx, "DELETE FROM wedding_room_tree WHERE couple_id=?", r.ID)
	default:
		return fmt.Errorf("invalid wedding tree command")
	}
	if e != nil {
		return e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, identity); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) MoveMarriageFurniture(ctx context.Context, role int64, srcC byte, srcSlot uint16, source uint32, dstC byte, dstSlot uint16, dest uint32, key string, identity []byte) error {
	if srcC > 1 || dstC > 1 || srcC == 0 && srcSlot > 255 || dstC == 0 && dstSlot > 255 || srcC == 1 && srcSlot >= 40 || dstC == 1 && dstSlot >= 40 || srcC == dstC && srcSlot == dstSlot || source == 0 {
		return fmt.Errorf("invalid wedding furniture destination")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ok, e := marriageReplay(ctx, tx, role, key, identity); e != nil || ok {
		return e
	}
	r, e := married(ctx, tx, role)
	if e != nil {
		return e
	}
	read := func(c byte, slot uint16) (item, count uint32, err error) {
		if c == 0 {
			err = tx.QueryRowContext(ctx, "SELECT item_id FROM wedding_room_item WHERE couple_id=? AND position=?", r.ID, slot).Scan(&item)
			if err == nil {
				count = 1
			}
		} else {
			err = tx.QueryRowContext(ctx, "SELECT item_id,count FROM wedding_room_storage WHERE couple_id=? AND slot=?", r.ID, slot).Scan(&item, &count)
		}
		if err == sql.ErrNoRows {
			err = nil
		}
		return
	}
	a, aq, e := read(srcC, srcSlot)
	if e != nil {
		return e
	}
	b, bq, e := read(dstC, dstSlot)
	if e != nil {
		return e
	}
	if a != source || aq == 0 || srcC != dstC && dest != source || srcC == dstC && dest != 0 && b != dest {
		return fmt.Errorf("stale wedding furniture")
	}
	write := func(c byte, slot uint16, item, count uint32) error {
		if c == 0 {
			if _, e := tx.ExecContext(ctx, "DELETE FROM wedding_room_item WHERE couple_id=? AND position=?", r.ID, slot); e != nil {
				return e
			}
			if count > 0 {
				_, e := tx.ExecContext(ctx, "INSERT INTO wedding_room_item VALUES(?,?,?)", r.ID, slot, item)
				return e
			}
		} else {
			if _, e := tx.ExecContext(ctx, "DELETE FROM wedding_room_storage WHERE couple_id=? AND slot=?", r.ID, slot); e != nil {
				return e
			}
			if count > 0 {
				_, e := tx.ExecContext(ctx, "INSERT INTO wedding_room_storage VALUES(?,?,?,?)", r.ID, slot, item, count)
				return e
			}
		}
		return nil
	}
	if srcC == 1 && dstC == 0 && aq > 1 {
		if bq != 0 {
			return fmt.Errorf("occupied room placement requires a single furniture")
		}
		aq--
		if e = write(srcC, srcSlot, a, aq); e != nil {
			return e
		}
		e = write(dstC, dstSlot, a, 1)
	} else if srcC == 0 && dstC == 1 && b == a {
		if e = write(srcC, srcSlot, 0, 0); e != nil {
			return e
		}
		e = write(dstC, dstSlot, a, bq+1)
	} else {
		if srcC == 0 && bq > 1 {
			return fmt.Errorf("room slot cannot hold a stack")
		}
		if e = write(srcC, srcSlot, b, bq); e != nil {
			return e
		}
		e = write(dstC, dstSlot, a, aq)
	}
	if e != nil {
		return e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, identity); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) DeleteMarriageFurniture(ctx context.Context, role int64, slot uint16, item, count uint32, key string, identity []byte) error {
	if slot >= 40 || item == 0 || count == 0 {
		return fmt.Errorf("invalid wedding storage delete")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ok, e := marriageReplay(ctx, tx, role, key, identity); e != nil || ok {
		return e
	}
	r, e := married(ctx, tx, role)
	if e != nil {
		return e
	}
	result, e := tx.ExecContext(ctx, "UPDATE wedding_room_storage SET count=count-? WHERE couple_id=? AND slot=? AND item_id=? AND count>=?", count, r.ID, slot, item, count)
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return fmt.Errorf("stale wedding furniture")
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM wedding_room_storage WHERE couple_id=? AND slot=? AND count=0", r.ID, slot); e != nil {
		return e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, identity); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) MarriageDailyTickets(ctx context.Context, role int64, day string, lookup func(uint32) (catalog.Item, bool)) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	r, e := marriageRelation(ctx, tx, role)
	if e != nil {
		return e
	}
	if r.State != 4 {
		return nil
	}
	var prior string
	e = tx.QueryRowContext(ctx, "SELECT supply_day FROM wedding_member_daily_supply WHERE character_id=?", role).Scan(&prior)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	if prior >= day {
		return nil
	}
	var have uint32
	if e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=?", role, MarriageTicket).Scan(&have); e != nil {
		return e
	}
	if have < MarriageTicketDaily {
		d, ok := lookup(MarriageTicket)
		if !ok || !d.Stackable {
			return fmt.Errorf("couple ticket absent from source")
		}
		lo, hi, ok := StackableSlotRange(d.Kind)
		if !ok {
			return fmt.Errorf("couple ticket bag type")
		}
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return e
		}
		if _, e = placeStackable(ctx, tx, role, d.ID, MarriageTicketDaily-have, catalog.EffectiveStackLimit(d.StackLimit), lo, hi, used); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT OR REPLACE INTO wedding_member_daily_supply VALUES(?,?)", role, day); e != nil {
		return e
	}
	return tx.Commit()
}

// Charge both real members only after the native two-human dungeon admission.
// This does not create AI partners or simulate party participation.
func (s *Store) ChargeMarriageDungeon(ctx context.Context, first, second int64, key string, identity []byte) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ok, e := marriageReplay(ctx, tx, first, key, identity); e != nil || ok {
		return e
	}
	r, e := married(ctx, tx, first)
	if e != nil {
		return e
	}
	if r.Partner(first) != second {
		return fmt.Errorf("requires the actual spouse")
	}
	for _, role := range []int64{first, second} {
		var remaining uint32 = MarriageTicketDaily
		rows, e := tx.QueryContext(ctx, "SELECT slot,quantity FROM stackable_items WHERE character_id=? AND template=? ORDER BY slot", role, MarriageTicket)
		if e != nil {
			return e
		}
		type st struct {
			slot uint16
			q    uint32
		}
		var stacks []st
		for rows.Next() {
			var x st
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
			count := min(remaining, x.q)
			if count > 0 {
				if e = consumeMarriageStack(ctx, tx, role, x.slot, MarriageTicket, count); e != nil {
					return e
				}
				remaining -= count
			}
			if remaining == 0 {
				break
			}
		}
		if remaining != 0 {
			return fmt.Errorf("insufficient spouse dungeon tickets")
		}
	}
	if e = saveMarriageReceipt(ctx, tx, first, key, identity); e != nil {
		return e
	}
	return tx.Commit()
}

func MarriageFurnitureTemplate(id uint32) bool {
	return id >= 10002684 && id <= 10002726 || id >= 10002769 && id <= 10002802
}

// BuyMarriageItem atomically charges actual love points, validates native bag
// placement and moves furniture to the real couple storage. The ACK row is
// retained for exact replay, even though the full bag refresh removes furniture.
func (s *Store) BuyMarriageItem(ctx context.Context, role int64, def catalog.Item, count, price uint32, key string, identity []byte) (Item, error) {
	var out Item
	if count == 0 || price == 0 || uint64(count)*uint64(price) > uint64(^uint32(0)) || !def.Stackable {
		return out, fmt.Errorf("invalid love point purchase")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS wedding_shop_receipt(character_id INTEGER NOT NULL,op_key TEXT NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL,PRIMARY KEY(character_id,op_key))"); e != nil {
		return out, e
	}
	if ok, e := marriageReplay(ctx, tx, role, key, identity); e != nil {
		return out, e
	} else if ok {
		e = tx.QueryRowContext(ctx, "SELECT slot,template,quantity FROM wedding_shop_receipt WHERE character_id=? AND op_key=?", role, key).Scan(&out.Slot, &out.Template, &out.Quantity)
		return out, e
	}
	r, e := married(ctx, tx, role)
	if e != nil {
		return out, e
	}
	cost := count * price
	if cost > r.Love {
		return out, fmt.Errorf("insufficient wedding love points")
	}
	lo, hi, ok := StackableSlotRange(def.Kind)
	if !ok {
		return out, fmt.Errorf("wedding item bag kind")
	}
	used, e := usedBagSlots(ctx, tx, role)
	if e != nil {
		return out, e
	}
	out, e = placeStackable(ctx, tx, role, def.ID, count, catalog.EffectiveStackLimit(def.StackLimit), lo, hi, used)
	if e != nil {
		return out, e
	}
	if MarriageFurnitureTemplate(def.ID) {
		var slot uint16
		var qty uint32
		e = tx.QueryRowContext(ctx, "SELECT slot,count FROM wedding_room_storage WHERE couple_id=? AND item_id=? AND count+?<=? ORDER BY slot LIMIT 1", r.ID, def.ID, count, catalog.EffectiveStackLimit(def.StackLimit)).Scan(&slot, &qty)
		if e == sql.ErrNoRows {
			for slot = 0; slot < 40; slot++ {
				var occupied bool
				if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM wedding_room_storage WHERE couple_id=? AND slot=?)", r.ID, slot).Scan(&occupied); e != nil {
					return out, e
				}
				if !occupied {
					break
				}
			}
			if slot >= 40 {
				return out, fmt.Errorf("wedding storage full")
			}
			qty = 0
		} else if e != nil {
			return out, e
		}
		if e = consumeMarriageStack(ctx, tx, role, out.Slot, def.ID, count); e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO wedding_room_storage VALUES(?,?,?,?) ON CONFLICT(couple_id,slot) DO UPDATE SET count=excluded.count", r.ID, slot, def.ID, qty+count); e != nil {
			return out, e
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE wedding_couple_member SET love_points=love_points-? WHERE character_id=? AND love_points>=?", cost, role, cost); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO wedding_shop_receipt VALUES(?,?,?,?,?)", role, key, out.Slot, out.Template, out.Quantity); e != nil {
		return out, e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, identity); e != nil {
		return out, e
	}
	return out, tx.Commit()
}
