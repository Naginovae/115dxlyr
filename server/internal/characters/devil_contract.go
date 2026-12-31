package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"dnflocal/internal/catalog"
)

// Account expiration is shared, but service usage resets per character at 06:00 CN.
type DevilState struct {
	Until [8]uint32
	Used  [8]byte
}

func devilDay(now int64) int64 { return (now + 7200) / 86400 }

func (s *Store) OpenDevilContracts(ctx context.Context, r *catalog.DevilContracts) error {
	if r == nil || len(r.Products) == 0 {
		return fmt.Errorf("empty devil service catalog")
	}
	if err := s.OpenMail(ctx); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS devil_service_cn(
 account TEXT NOT NULL,slot INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 7),
 expires INTEGER NOT NULL CHECK(expires BETWEEN 1 AND 2147483647),PRIMARY KEY(account,slot));
 CREATE TABLE IF NOT EXISTS devil_daily_cn(
 role INTEGER NOT NULL REFERENCES characters(id),slot INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 7),
 day INTEGER NOT NULL,used INTEGER NOT NULL CHECK(used BETWEEN 1 AND 255),PRIMARY KEY(role,slot));
 CREATE TABLE IF NOT EXISTS devil_receipt_cn(
 role INTEGER NOT NULL REFERENCES characters(id),request TEXT NOT NULL,cart TEXT NOT NULL,
 PRIMARY KEY(role,request));`)
	if err == nil {
		s.devilContracts = r
	}
	return err
}
func (s *Store) DevilProduct(id uint32) bool {
	if s.devilContracts == nil {
		return false
	}
	_, ok := s.devilContracts.Products[id]
	return ok
}
func (s *Store) DevilItem(id uint32) bool {
	if s.devilContracts == nil {
		return false
	}
	_, ok := s.devilContracts.Items[id]
	return ok
}

// The service applies to monster loot on the quest tab only. It must not
// multiply quest turn-in rewards, ordinary materials or event packages.
func (s *Store) DevilQuestLoot(ctx context.Context, role int64) uint32 {
	if s.devilContracts == nil {
		return 1
	}
	d, e := s.DevilState(ctx, role, time.Now())
	if e != nil || d.Until[catalog.DevilHelper] == 0 {
		return 1
	}
	return 1 + s.devilContracts.QuestBonus/100
}

func grantDevil(ctx context.Context, tx *sql.Tx, account string, now int64, offer catalog.DevilOffer, n uint32) error {
	if n == 0 || offer.Mask == 0 || offer.Days == 0 || uint64(offer.Days)*uint64(n) > math.MaxInt32/86400 {
		return fmt.Errorf("invalid devil service duration")
	}
	for slot := 0; slot < 8; slot++ {
		if offer.Mask&(1<<slot) == 0 {
			continue
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO devil_service_cn(account,slot,expires) VALUES(?,?,?+?)
    ON CONFLICT(account,slot) DO UPDATE SET expires=max(expires,?)+?`,
			account, slot, now, offer.Days*n*86400, now, offer.Days*n*86400)
		if err != nil {
			return err
		}
	}
	return nil
}

// One receipt per authenticated session/packet sequence. The fee is always
// calculated from server data. Store the receipt in the same transaction so a
// delayed duplicate cannot renew a second time, even after another purchase.
func (s *Store) BuyDevil(ctx context.Context, role int64, key string, cart []CeraPurchaseItem, at time.Time) (balance, price uint32, replayed bool, err error) {
	if s.devilContracts == nil || key == "" || len(cart) == 0 || len(cart) > 8 {
		return 0, 0, false, fmt.Errorf("invalid devil cart")
	}
	var mask byte
	for _, row := range cart {
		offer := s.devilContracts.Products[row.CommodityID]
		if offer.Price == 0 || row.Quantity == 0 || offer.Mask == 0 || offer.Mask&mask != 0 ||
			uint64(row.Quantity)*uint64(offer.Price) > math.MaxInt32-uint64(price) {
			return 0, 0, false, fmt.Errorf("invalid devil shop quantity or option")
		}
		mask |= offer.Mask
		price += row.Quantity * offer.Price
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, price, false, e
	}
	defer tx.Rollback()
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return 0, price, false, e
	}
	owner, e := s.ceraOwner(ctx, tx, role)
	if e != nil {
		return 0, price, false, e
	}
	if e = tx.QueryRowContext(ctx, s.ceraReadSQL(), owner).Scan(&balance); e != nil {
		return 0, price, false, e
	}
	fingerprint := fmt.Sprint(cart)
	var original string
	e = tx.QueryRowContext(ctx, "SELECT cart FROM devil_receipt_cn WHERE role=? AND request=?", role, key).Scan(&original)
	if e == nil {
		if original != fingerprint {
			return balance, price, false, fmt.Errorf("conflicting devil receipt")
		}
		return balance, price, true, nil
	}
	if e != sql.ErrNoRows {
		return balance, price, false, e
	}
	if balance < price {
		return balance, price, false, fmt.Errorf("cera insufficient: have %d want %d", balance, price)
	}
	for _, row := range cart {
		if e = grantDevil(ctx, tx, account, at.Unix(), s.devilContracts.Products[row.CommodityID], row.Quantity); e != nil {
			return balance, price, false, e
		}
	}
	if _, e = tx.ExecContext(ctx, s.ceraWriteSQL(), balance-price, owner); e != nil {
		return balance, price, false, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO devil_receipt_cn VALUES(?,?,?)", role, key, fingerprint); e != nil {
		return balance, price, false, e
	}
	return balance - price, price, false, tx.Commit()
}

func (s *Store) UseDevilItem(ctx context.Context, role int64, slot uint16, id uint32) (Item, error) {
	if !s.DevilItem(id) {
		return Item{}, fmt.Errorf("invalid devil item")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return Item{}, err
	}
	used, err := consumeMedicine(ctx, tx, role, slot, id)
	if err != nil {
		return Item{}, err
	}
	if err = grantDevil(ctx, tx, account, time.Now().Unix(), s.devilContracts.Items[id], 1); err != nil {
		return Item{}, err
	}
	return used, tx.Commit()
}

var ErrDevilUnavailable = errors.New("devil service inactive or daily limit reached")

func (s *Store) useDevil(ctx context.Context, tx *sql.Tx, role int64, slot byte, now int64) error {
	if s.devilContracts == nil || slot > 7 || s.devilContracts.Limits[slot] == 0 {
		return ErrDevilUnavailable
	}
	day := devilDay(now)
	res, e := tx.ExecContext(ctx, `INSERT INTO devil_daily_cn(role,slot,day,used)
 SELECT c.id,d.slot,?,1 FROM characters c JOIN devil_service_cn d ON c.account=d.account
 WHERE c.id=? AND d.slot=? AND d.expires>?
 ON CONFLICT(role,slot) DO UPDATE SET day=excluded.day,used=CASE WHEN day<excluded.day THEN 1 ELSE used+1 END
 WHERE day<excluded.day OR (day=excluded.day AND used<?)`, day, role, slot, now, s.devilContracts.Limits[slot])
	if e != nil {
		return e
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrDevilUnavailable
	}
	return nil
}

func (s *Store) DevilState(ctx context.Context, role int64, at time.Time) (DevilState, error) {
	var d DevilState
	if s.devilContracts == nil {
		return d, nil
	}
	now := at.Unix()
	rows, e := s.db.QueryContext(ctx, `SELECT d.slot,d.expires,coalesce(u.used,0)
 FROM characters c JOIN devil_service_cn d ON c.account=d.account
 LEFT JOIN devil_daily_cn u ON u.role=c.id AND u.slot=d.slot AND u.day=?
 WHERE c.id=? AND d.expires>?`, devilDay(now), role, now)
	if e != nil {
		return d, e
	}
	defer rows.Close()
	for rows.Next() {
		var slot, used byte
		var until uint32
		if e = rows.Scan(&slot, &until, &used); e != nil {
			return d, e
		}
		d.Until[slot], d.Used[slot] = until, used
	}
	return d, rows.Err()
}

func (s *Store) DevilHelpers(ctx context.Context, role int64, at time.Time) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return e
	}
	now := at.Unix()
	if e = s.useDevil(ctx, tx, role, catalog.DevilHelper, now); e != nil {
		return e
	}
	c := attendanceClaim{key: fmt.Sprintf("devil:%d:%d", role, devilDay(now)), title: "魔王之契约任务助手"}
	for _, id := range s.devilContracts.Helpers {
		c.items = append(c.items, attendanceItem{asset: MailAttachment{Template: id, Count: 1, Kind: "[waste]"}})
	}
	var r LocalAttendanceResult
	r.Through = now
	if e = r.deliver(ctx, tx, role, account, c); e != nil {
		return e
	}
	return tx.Commit()
}

// Only server-resolved, damaged equipped items participate in free repair.
func (s *Store) UseDevilService(ctx context.Context, role int64, slot byte, at time.Time, repair map[uint32]uint16) error {
	if slot != catalog.DevilRepair && slot != catalog.DevilStamina && slot != catalog.DevilBuff {
		return ErrDevilUnavailable
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = s.useDevil(ctx, tx, role, slot, at.Unix()); e != nil {
		return e
	}
	if slot == catalog.DevilRepair {
		var repaired int64
		for id, cap := range repair {
			res, err := tx.ExecContext(ctx, `UPDATE items SET durability=? WHERE character_id=? AND space=3 AND slot BETWEEN 12 AND 25 AND template=? AND durability<?`, cap, role, id, cap)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			repaired += n
		}
		if repaired == 0 {
			return fmt.Errorf("no damaged equipment")
		}
	}
	return tx.Commit()
}
