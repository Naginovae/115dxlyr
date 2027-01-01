package characters

import (
	"bytes"
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"math"
	"time"
)

func DecodeEventExchangeBuy567(body []byte) (BuyRequest, error) {
	r, e := decodeBuyEnvelope(body)
	if e != nil || len(body) != 24 || !catalog.EventExchangeShop567(r.Shop) || r.Quantity == 0 {
		return r, fmt.Errorf("invalid event exchange envelope")
	}
	switch r.PacketType {
	case 7, 9, 10, 36:
		return r, nil
	}
	return r, fmt.Errorf("unsupported event exchange type")
}

func eventExchangePeriod567(o catalog.EventExchangeOffer567, now time.Time) string {
	prefix := "event:primeval567"
	if o.Currency == catalog.DestinyExchangeCoin567 {
		prefix = "event:destiny3-567"
	}
	if !o.Weekly {
		return prefix + ":accumulate"
	}
	t := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	week := t.AddDate(0, 0, -((int(t.Weekday()) - int(time.Thursday) + 7) % 7)).Format("2006-01-02")
	return prefix + ":weekly:" + week
}

type EventExchangeResult567 struct {
	Item   Item
	Gold   uint32
	Replay bool
}

func (s *Store) BuyEventExchange567(ctx context.Context, role Role, rules *catalog.EventExchangeRules567, r BuyRequest, key string, now time.Time) (EventExchangeResult567, error) {
	var out EventExchangeResult567
	if role.ID <= 0 || rules == nil || key == "" || r.Quantity == 0 || r.Quantity > 9999 || now.Unix() <= 0 {
		return out, fmt.Errorf("invalid event exchange")
	}
	switch r.PacketType {
	case 7, 9, 10, 36:
	default:
		return out, fmt.Errorf("invalid event packet type")
	}
	o, ok := rules.Offer(r.Shop, r.NPC, r.Slot, r.Template)
	if !ok || !rules.Ready(r.Template) {
		return out, fmt.Errorf("event product use not available")
	}
	if int32(role.Level) < o.Item.MinimumLevel {
		return out, fmt.Errorf("event purchase level too low")
	}
	total := uint64(o.Cost) * uint64(r.Quantity)
	if total == 0 || total > math.MaxInt32 {
		return out, fmt.Errorf("invalid event material cost")
	}
	lo, hi, ok := StackableSlotRange(o.Item.Kind)
	if !ok || !o.Item.Stackable {
		return out, fmt.Errorf("unsupported event product page")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	account, e := eventInventoryPrepare567(ctx, tx, role.ID, true)
	if e != nil {
		return out, e
	}
	payload, e := json.Marshal(r)
	if e != nil {
		return out, e
	}
	var prev, record []byte
	e = tx.QueryRowContext(ctx, "SELECT payload,result,gold FROM event_exchange_receipt567 WHERE account=? AND role=? AND request_key=?", account, role.ID, key).Scan(&prev, &record, &out.Gold)
	if e == nil {
		if !bytes.Equal(prev, payload) {
			return out, fmt.Errorf("event exchange replay conflict")
		}
		if e = json.Unmarshal(record, &out.Item); e != nil {
			return out, e
		}
		out.Replay = true
		return out, tx.Commit()
	} else if e != sql.ErrNoRows {
		return out, e
	}
	if o.Limit != 0 {
		if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS season_quota567(account TEXT NOT NULL,commodity INTEGER NOT NULL,period TEXT NOT NULL,spent INTEGER NOT NULL,PRIMARY KEY(account,commodity,period))"); e != nil {
			return out, e
		}
		quota := SeasonQuota567{Commodity: o.Template, Limit: o.Limit, Period: eventExchangePeriod567(o, now)}
		if e = quota.reserveUnits(ctx, tx, role.ID, r.Quantity); e != nil {
			return out, e
		}
	}
	if _, e = eventInventoryChange567(ctx, tx, account, o.Currency, -int64(total)); e != nil {
		return out, e
	}
	used, e := usedBagSlots(ctx, tx, role.ID)
	if e != nil {
		return out, e
	}
	out.Item, e = placeStackable(ctx, tx, role.ID, o.Template, r.Quantity, o.Item.StackLimit, lo, hi, used)
	if e != nil {
		return out, e
	}
	if e = tx.QueryRowContext(ctx, "SELECT coalesce((SELECT gold FROM wallets WHERE character_id=?),0)", role.ID).Scan(&out.Gold); e != nil {
		return out, e
	}
	record, e = json.Marshal(out.Item)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO event_exchange_receipt567 VALUES(?,?,?,?,?,?)", account, role.ID, key, payload, record, out.Gold); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

type EventExchangeCount567 struct{ Template, Spent uint32 }

func (s *Store) EventExchangeCounts567(ctx context.Context, role int64, rules *catalog.EventExchangeRules567, now time.Time) ([]EventExchangeCount567, error) {
	if rules == nil {
		return nil, fmt.Errorf("missing exchange rules")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return nil, e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='season_quota567')").Scan(&exists); e != nil || !exists {
		return nil, e
	}
	var out []EventExchangeCount567
	seen := map[uint32]bool{}
	for _, rows := range rules.Offers {
		for _, o := range rows {
			if o.Limit == 0 || seen[o.Template] {
				continue
			}
			seen[o.Template] = true
			var n uint32
			e = tx.QueryRowContext(ctx, "SELECT spent FROM season_quota567 WHERE account=? AND commodity=? AND period=?", account, o.Template, eventExchangePeriod567(o, now)).Scan(&n)
			if e == sql.ErrNoRows {
				continue
			}
			if e != nil {
				return nil, e
			}
			out = append(out, EventExchangeCount567{o.Template, n})
		}
	}
	return out, tx.Commit()
}
