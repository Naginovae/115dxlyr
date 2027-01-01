package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

const WeddingCapsuleItem567 uint32 = 10002910
const weddingExtraSchema567 = `
CREATE TABLE IF NOT EXISTS wedding_booking_567(couple_id INTEGER PRIMARY KEY,proposer INTEGER NOT NULL,kind INTEGER NOT NULL,delay INTEGER NOT NULL,channel INTEGER NOT NULL,hall INTEGER NOT NULL,start_at INTEGER NOT NULL,escrow INTEGER NOT NULL,state INTEGER NOT NULL CHECK(state BETWEEN 0 AND 3),created_at INTEGER NOT NULL,finished_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS wedding_booking_ticket_567(couple_id INTEGER PRIMARY KEY,proposer INTEGER NOT NULL,template INTEGER NOT NULL,slot INTEGER NOT NULL,quantity INTEGER NOT NULL CHECK(quantity=1),stack_limit INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS wedding_capsule_567(couple_id INTEGER NOT NULL,character_id INTEGER NOT NULL,gauge INTEGER NOT NULL CHECK(gauge BETWEEN 0 AND 10),owned INTEGER NOT NULL CHECK(owned BETWEEN 0 AND 10),pending INTEGER NOT NULL CHECK(pending>=0),taken_day TEXT NOT NULL,taken_count INTEGER NOT NULL CHECK(taken_count BETWEEN 0 AND 10),PRIMARY KEY(couple_id,character_id));`

type WeddingBooking567 struct {
	Couple, Proposer     int64
	Kind, State          byte
	Delay, Channel, Hall uint32
	StartAt              int64
	Escrow               uint32
	EscrowTicket         uint32
}
type WeddingCapsule567 struct {
	Gauge, Owned, Pending, Taken uint32
	Day                          string
}

func (s *Store) OpenMarriageFeatures567(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, weddingExtraSchema567)
	return e
}
func readBooking567(ctx context.Context, q marriageQuery, couple int64) (WeddingBooking567, error) {
	var b WeddingBooking567
	e := q.QueryRowContext(ctx, "SELECT b.couple_id,b.proposer,b.kind,b.state,b.delay,b.channel,b.hall,b.start_at,b.escrow,coalesce(t.template,0) FROM wedding_booking_567 b LEFT JOIN wedding_booking_ticket_567 t ON t.couple_id=b.couple_id WHERE b.couple_id=?", couple).Scan(&b.Couple, &b.Proposer, &b.Kind, &b.State, &b.Delay, &b.Channel, &b.Hall, &b.StartAt, &b.Escrow, &b.EscrowTicket)
	if e == sql.ErrNoRows {
		return WeddingBooking567{}, nil
	}
	return b, e
}
func (s *Store) WeddingBooking567(ctx context.Context, role int64) (WeddingBooking567, error) {
	r, e := s.Marriage(ctx, role)
	if e != nil || r.ID == 0 {
		return WeddingBooking567{}, e
	}
	return readBooking567(ctx, s.db, r.ID)
}

// Ceremony fee is derived from current PVF, not user request or old guessed
// zero price. Type2 consumes only the source-authored actual ticket.
func (s *Store) OfferWedding567(ctx context.Context, role, target int64, kind, minute byte, rules *catalog.WeddingCeremonyRules567, now time.Time, key string, raw []byte, transport bool) error {
	if !transport || rules == nil || kind > 2 || int(minute) >= len(rules.Minutes) {
		return fmt.Errorf("unverified ceremony type or time")
	}
	fee, ok := rules.Types[kind]
	if !ok || !weddingKnownFee567(fee) {
		return fmt.Errorf("ceremony fee source absent")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if seen, e := marriageReplay(ctx, tx, role, key, raw); e != nil || seen {
		return e
	}
	r, e := marriageRelation(ctx, tx, role)
	if e != nil || r.ID == 0 || r.State != 1 || r.Partner(role) != target {
		return fmt.Errorf("ceremony requires engaged partners")
	}
	b, e := readBooking567(ctx, tx, r.ID)
	if e != nil {
		return e
	}
	if fee.Ticket != 0 {
		if _, e := weddingTicketSlot567(ctx, tx, role, fee.Ticket, fee.TicketLimit); e != nil {
			return e
		}
	}
	if b.Couple != 0 && b.State < 2 {
		return fmt.Errorf("active ceremony already exists")
	}
	// Offer does not charge the other person. Charge proposer only when actual
	// partner explicitly accepts and both connections are eligible.
	if _, e = tx.ExecContext(ctx, "INSERT INTO wedding_booking_567(couple_id,proposer,kind,delay,channel,hall,start_at,escrow,state,created_at,finished_at) VALUES(?,?,?,?,0,0,0,0,0,?,0) ON CONFLICT(couple_id) DO UPDATE SET proposer=excluded.proposer,kind=excluded.kind,delay=excluded.delay,channel=0,hall=0,start_at=0,escrow=0,state=0,created_at=excluded.created_at,finished_at=0", r.ID, role, kind, rules.Minutes[minute], now.Unix()); e != nil {
		return e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, raw); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) AcceptWedding567(ctx context.Context, role, proposer int64, accept bool, kind, minute byte, channel uint32, halls []uint32, rules *catalog.WeddingCeremonyRules567, now time.Time, key string, raw []byte, transport bool) (WeddingBooking567, error) {
	var out WeddingBooking567
	if !transport || rules == nil || channel == 0 || kind > 2 || int(minute) >= len(rules.Minutes) {
		return out, fmt.Errorf("ceremony transport or type not verified")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	r, e := marriageRelation(ctx, tx, role)
	if e != nil || r.ID == 0 || r.Partner(role) != proposer {
		return out, fmt.Errorf("ceremony partner invalid")
	}
	out, e = readBooking567(ctx, tx, r.ID)
	if e != nil {
		return out, e
	}
	if replay, e := marriageReplay(ctx, tx, role, key, raw); e != nil || replay {
		return out, e
	}
	if r.State != 1 || out.Couple != r.ID || (out.State != 0 && (accept || out.State != 1 || now.Unix() >= out.StartAt)) || out.Proposer != proposer || out.Kind != kind || out.Delay != rules.Minutes[minute] {
		return out, fmt.Errorf("stale or mismatched booking")
	}
	if !accept {
		if e = releaseWeddingTicket567(ctx, tx, out, true); e != nil {
			return out, e
		}
		if out.Escrow != 0 {
			res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold+? WHERE character_id=? AND gold<=?", out.Escrow, out.Proposer, uint64(^uint32(0))-uint64(out.Escrow))
			if e != nil {
				return out, e
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return out, fmt.Errorf("refund overflow")
			}
		}
		if _, e = tx.ExecContext(ctx, "UPDATE wedding_booking_567 SET state=3,escrow=0,finished_at=? WHERE couple_id=?", now.Unix(), r.ID); e != nil {
			return out, e
		}
		out.State = 3
		out.Escrow = 0
		out.EscrowTicket = 0
	} else {
		fee, ok := rules.Types[kind]
		if !ok || !weddingKnownFee567(fee) {
			return out, fmt.Errorf("unknown ceremony fee")
		}
		// Server-owned hall allocation. No client-supplied arbitrary hall, and
		// one live reservation per channel/hall to prevent couples overlapping.
		for _, hall := range halls {
			if hall < 6 || hall > 35 {
				continue
			}
			var used bool
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM wedding_booking_567 WHERE channel=? AND hall=? AND state=1)", channel, hall).Scan(&used); e != nil {
				return out, e
			}
			if !used {
				out.Hall = hall
				break
			}
		}
		if out.Hall == 0 {
			return out, fmt.Errorf("no available ceremony hall")
		}
		if fee.Ticket != 0 {
			if e = reserveWeddingTicket567(ctx, tx, r.ID, proposer, fee); e != nil {
				return out, e
			}
			out.EscrowTicket = fee.Ticket
		} else {
			res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", fee.Gold, proposer, fee.Gold)
			if e != nil {
				return out, e
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return out, fmt.Errorf("ceremony proposer cannot pay")
			}
		}
		out.Channel, out.StartAt, out.Escrow, out.State = channel, now.Unix()+int64(out.Delay), fee.Gold, 1
		if _, e = tx.ExecContext(ctx, "UPDATE wedding_booking_567 SET channel=?,hall=?,start_at=?,escrow=?,state=1 WHERE couple_id=? AND state=0", channel, out.Hall, out.StartAt, fee.Gold, r.ID); e != nil {
			return out, e
		}
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, raw); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// Finish only after both genuine, current connection generations were
// verified in the reserved hall. Otherwise refund escrow once and preserve
// engagement; no ceremony rewards or marriage without attendance.
func (s *Store) FinishWedding567(ctx context.Context, role int64, expected WeddingBooking567, bothPresent bool, now time.Time, transport bool) (WeddingBooking567, error) {
	var out WeddingBooking567
	if !transport {
		return out, fmt.Errorf("ceremony transport unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	r, e := marriageRelation(ctx, tx, role)
	if e != nil || r.ID == 0 {
		return out, fmt.Errorf("ceremony relation absent")
	}
	out, e = readBooking567(ctx, tx, r.ID)
	if e != nil {
		return out, e
	}
	if out.Couple != expected.Couple {
		return out, fmt.Errorf("stale ceremony identity")
	}
	if out.State == 2 || out.State == 3 {
		return out, tx.Commit()
	}
	if out != expected || r.State != 1 || out.State != 1 || now.Unix() < out.StartAt {
		return out, fmt.Errorf("ceremony not due")
	}
	if bothPresent {
		res, e := tx.ExecContext(ctx, "UPDATE wedding_couple SET state=4,married_at=? WHERE couple_id=? AND state=1", now.Unix(), r.ID)
		if e != nil {
			return out, e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return out, fmt.Errorf("ceremony changed")
		}
		// Existing actual local source awarded type0=10,type1=30 love.
		love := uint32(10)
		if out.Kind == 1 {
			love = 30
		} else if out.Kind == 2 {
			love = 100
		}
		res, e = tx.ExecContext(ctx, "UPDATE wedding_couple_member SET love_points=? WHERE couple_id=?", love, r.ID)
		if e != nil {
			return out, e
		}
		if n, _ := res.RowsAffected(); n != 2 {
			return out, fmt.Errorf("couple membership incomplete")
		}
		out.State = 2
	} else {
		res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold+? WHERE character_id=? AND gold<=?", out.Escrow, out.Proposer, uint64(^uint32(0))-uint64(out.Escrow))
		if e != nil {
			return out, e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return out, fmt.Errorf("ceremony refund overflow")
		}
		out.State = 3
	}
	if e = releaseWeddingTicket567(ctx, tx, out, !bothPresent); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE wedding_booking_567 SET state=?,escrow=0,finished_at=? WHERE couple_id=? AND state=1", out.State, now.Unix(), r.ID); e != nil {
		return out, e
	}
	out.Escrow = 0
	out.EscrowTicket = 0
	return out, tx.Commit()
}
func readCapsule567(ctx context.Context, tx *sql.Tx, r MarriageRelation, role int64, day string) (WeddingCapsule567, error) {
	var v WeddingCapsule567
	if _, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO wedding_capsule_567 VALUES(?,?,0,0,0,?,0)", r.ID, role, day); e != nil {
		return v, e
	}
	e := tx.QueryRowContext(ctx, "SELECT gauge,owned,pending,taken_day,taken_count FROM wedding_capsule_567 WHERE couple_id=? AND character_id=?", r.ID, role).Scan(&v.Gauge, &v.Owned, &v.Pending, &v.Day, &v.Taken)
	if v.Day != day {
		v.Day, v.Taken = day, 0
	}
	return v, e
}
func saveCapsule567(ctx context.Context, tx *sql.Tx, r MarriageRelation, role int64, v WeddingCapsule567) error {
	_, e := tx.ExecContext(ctx, "UPDATE wedding_capsule_567 SET gauge=?,owned=?,pending=?,taken_day=?,taken_count=? WHERE couple_id=? AND character_id=?", v.Gauge, v.Owned, v.Pending, v.Day, v.Taken, r.ID, role)
	return e
}
func (s *Store) WeddingCapsule567(ctx context.Context, role int64, now time.Time) (WeddingCapsule567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return WeddingCapsule567{}, e
	}
	defer tx.Rollback()
	r, e := married(ctx, tx, role)
	if e != nil {
		return WeddingCapsule567{}, e
	}
	v, e := readCapsule567(ctx, tx, r, role, now.In(time.FixedZone("CN", 8*3600)).Format("20060102"))
	if e != nil {
		return v, e
	}
	return v, tx.Commit()
}
func (s *Store) WeddingCapsuleAction567(ctx context.Context, role int64, op uint16, now time.Time, key string, raw []byte, lookup func(uint32) (catalog.Item, bool), transport bool) (WeddingCapsule567, error) {
	var out WeddingCapsule567
	if !transport || lookup == nil || op < 1046 || op > 1048 {
		return out, fmt.Errorf("capsule transport unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	r, e := married(ctx, tx, role)
	if e != nil {
		return out, e
	}
	day := now.In(time.FixedZone("CN", 8*3600)).Format("20060102")
	out, e = readCapsule567(ctx, tx, r, role, day)
	if e != nil {
		return out, e
	}
	if replay, e := marriageReplay(ctx, tx, role, key, raw); e != nil || replay {
		return out, e
	}
	switch op {
	case 1046:
		if out.Gauge < 2 || out.Owned >= 10 {
			return out, fmt.Errorf("capsule gauge or ownership limit")
		}
		out.Gauge -= 2
		out.Owned++
	case 1047:
		if out.Owned == 0 {
			return out, fmt.Errorf("no owned capsule")
		}
		peer := r.Partner(role)
		v, e := readCapsule567(ctx, tx, r, peer, day)
		if e != nil {
			return out, e
		}
		if v.Pending >= 2147483647 {
			return out, fmt.Errorf("capsule pending overflow")
		}
		v.Pending++
		out.Owned--
		if e = saveCapsule567(ctx, tx, r, peer, v); e != nil {
			return out, e
		}
	case 1048:
		if out.Pending == 0 || out.Taken >= 10 {
			return out, fmt.Errorf("capsule pending or daily limit")
		}
		def, ok := lookup(WeddingCapsuleItem567)
		if !ok || !def.Stackable || def.Kind != "[etc]" {
			return out, fmt.Errorf("capsule source unavailable")
		}
		lo, hi, ok := StackableSlotRange(def.Kind)
		if !ok {
			return out, fmt.Errorf("capsule bag unknown")
		}
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return out, e
		}
		if _, e = placeStackable(ctx, tx, role, WeddingCapsuleItem567, 1, def.StackLimit, lo, hi, used); e != nil {
			return out, e
		}
		out.Pending--
		out.Taken++
	}
	if e = saveCapsule567(ctx, tx, r, role, out); e != nil {
		return out, e
	}
	if e = saveMarriageReceipt(ctx, tx, role, key, raw); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

func weddingKnownFee567(f catalog.WeddingCeremonyType567) bool {
	return f.Kind < 2 && f.Gold > 0 && f.Ticket == 0 || f.Kind == 2 && f.Gold == 0 && f.Ticket == 2683401 && f.TicketCount == 1 && f.TicketLimit == 1000
}
func weddingTicketSlot567(ctx context.Context, tx *sql.Tx, role int64, template, limit uint32) (uint16, error) {
	var slot uint16
	e := tx.QueryRowContext(ctx, `SELECT slot FROM stackable_items WHERE character_id=? AND template=? AND quantity BETWEEN 1 AND ? AND ((slot BETWEEN 121 AND 176) OR (slot BETWEEN 3 AND 8)) ORDER BY slot LIMIT 1`, role, template, limit).Scan(&slot)
	if e != nil {
		return 0, fmt.Errorf("wedding proposer must own the luxury ticket: %w", e)
	}
	return slot, nil
}
func reserveWeddingTicket567(ctx context.Context, tx *sql.Tx, couple, role int64, fee catalog.WeddingCeremonyType567) error {
	slot, e := weddingTicketSlot567(ctx, tx, role, fee.Ticket, fee.TicketLimit)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO wedding_booking_ticket_567 VALUES(?,?,?,?,1,?)`, couple, role, fee.Ticket, slot, fee.TicketLimit); e != nil {
		return e
	}
	res, e := tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=? AND quantity>0`, role, slot, fee.Ticket)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("wedding ticket moved")
	}
	_, e = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=0`, role, slot, fee.Ticket)
	return e
}
func releaseWeddingTicket567(ctx context.Context, tx *sql.Tx, b WeddingBooking567, refund bool) error {
	if b.EscrowTicket == 0 {
		return nil
	}
	var role int64
	var slot uint16
	var template, count, limit uint32
	e := tx.QueryRowContext(ctx, `SELECT proposer,template,slot,quantity,stack_limit FROM wedding_booking_ticket_567 WHERE couple_id=?`, b.Couple).Scan(&role, &template, &slot, &count, &limit)
	if e != nil {
		return e
	}
	if role != b.Proposer || template != b.EscrowTicket || template != 2683401 || count != 1 || limit != 1000 {
		return fmt.Errorf("invalid wedding ticket escrow")
	}
	if refund {
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return e
		}
		var existing, quantity uint32
		e = tx.QueryRowContext(ctx, `SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?`, role, slot).Scan(&existing, &quantity)
		if e == nil && existing == template && quantity < limit {
			_, e = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=quantity+1 WHERE character_id=? AND slot=?`, role, slot)
			if e != nil {
				return e
			}
		} else if e == sql.ErrNoRows && !used[uint32(slot)] {
			if _, e = tx.ExecContext(ctx, `INSERT INTO stackable_items VALUES(?,?,?,1)`, role, slot, template); e != nil {
				return e
			}
		} else {
			if e != nil && e != sql.ErrNoRows {
				return e
			}
			min, max, _ := StackableSlotRange("[material]")
			if _, e = placeStackable(ctx, tx, role, template, 1, limit, min, max, used); e != nil {
				return e
			}
		}
	}
	_, e = tx.ExecContext(ctx, `DELETE FROM wedding_booking_ticket_567 WHERE couple_id=?`, b.Couple)
	return e
}
