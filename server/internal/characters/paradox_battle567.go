package characters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/hex"
	"encoding/json"
	"fmt"
	randv2 "math/rand/v2"
	"time"
)

type ParadoxBattle567 struct {
	Token                      string
	Role                       int64
	Region, Preset, Area, Cell byte
	Prize                      catalog.ParadoxPrize567
}
type ParadoxSettlement567 struct {
	Battle     ParadoxBattle567
	Board      ParadoxBoard567
	Mailed     bool
	Replay     bool
	Relic      byte
	HuntCredit bool
}

const paradoxBattleSchema567 = `CREATE TABLE IF NOT EXISTS paradox_paid_567(account TEXT PRIMARY KEY,token TEXT NOT NULL UNIQUE,role INTEGER NOT NULL,region INTEGER NOT NULL,preset INTEGER NOT NULL,area INTEGER NOT NULL,cell INTEGER NOT NULL);CREATE TABLE IF NOT EXISTS paradox_settlement_567(token TEXT PRIMARY KEY,account TEXT NOT NULL,role INTEGER NOT NULL,response BLOB NOT NULL);CREATE TABLE IF NOT EXISTS paradox_abandon_567(token TEXT PRIMARY KEY,account TEXT NOT NULL,role INTEGER NOT NULL);CREATE TABLE IF NOT EXISTS paradox_region_history_567(account TEXT NOT NULL,region INTEGER NOT NULL,preset INTEGER NOT NULL,visible INTEGER NOT NULL,cleared INTEGER NOT NULL,PRIMARY KEY(account,region));CREATE TABLE IF NOT EXISTS paradox_pending_relic_567(account TEXT PRIMARY KEY,relic INTEGER NOT NULL CHECK(relic BETWEEN 1 AND 7));CREATE TABLE IF NOT EXISTS paradox_hunt_credit_567(account TEXT PRIMARY KEY,day TEXT NOT NULL,credits INTEGER NOT NULL);`
const paradoxCenterMask567 = (uint64(1) << 3) | (uint64(1) << 10) | (uint64(1) << 17) | (uint64(1) << 24) | (uint64(1) << 31)

func paradoxBattleBoard567(ctx context.Context, tx *sql.Tx, role int64) (string, ParadoxBoard567, error) {
	var account string
	var b ParadoxBoard567
	var lv byte
	if e := tx.QueryRowContext(ctx, "SELECT account,level FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&account, &lv); e != nil || lv < 115 {
		return account, b, fmt.Errorf("paradox requires level115 owner")
	}
	if _, e := tx.ExecContext(ctx, paradoxBattleSchema567); e != nil {
		return account, b, e
	}
	var raw []byte
	if e := tx.QueryRowContext(ctx, "SELECT state FROM paradox_board_567 WHERE account=?", account).Scan(&raw); e != nil {
		return account, b, e
	}
	if e := json.Unmarshal(raw, &b); e != nil {
		return account, b, e
	}
	if b.Region >= 50 || b.Preset >= 5 || b.Visible>>35 != 0 || b.Cleared&^b.Visible != 0 {
		return account, b, fmt.Errorf("invalid saved paradox board")
	}
	return account, b, nil
}
func saveParadoxBattleBoard567(ctx context.Context, tx *sql.Tx, account string, b ParadoxBoard567) error {
	raw, e := json.Marshal(b)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "UPDATE paradox_board_567 SET state=? WHERE account=?", raw, account)
	return e
}
func readParadoxPaid567(ctx context.Context, tx *sql.Tx, account string, cat catalog.ParadoxBattleCatalog567) (ParadoxBattle567, error) {
	var p ParadoxBattle567
	e := tx.QueryRowContext(ctx, "SELECT token,role,region,preset,area,cell FROM paradox_paid_567 WHERE account=?", account).Scan(&p.Token, &p.Role, &p.Region, &p.Preset, &p.Area, &p.Cell)
	if e != nil {
		return p, e
	}
	p.Prize, e = cat.Plan(p.Region, p.Preset, p.Area, p.Cell)
	return p, e
}

// Only call with an already validated server-owned scene admission. The
// callback prepares/validates native map and reward definitions before a ticket
// is charged; no client request currently invokes this backend.
func (s *Store) AdmitParadoxBattle567(ctx context.Context, role int64, cat catalog.ParadoxBattleCatalog567, area, cell byte, validate func(catalog.ParadoxPrize567) error) (ParadoxBattle567, error) {
	var p ParadoxBattle567
	if validate == nil || area >= 5 || cell >= 7 {
		return p, fmt.Errorf("missing validated paradox plan")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return p, e
	}
	defer tx.Rollback()
	account, b, e := paradoxBattleBoard567(ctx, tx, role)
	if e != nil {
		return p, e
	}
	prior, e := readParadoxPaid567(ctx, tx, account, cat)
	if e == nil {
		if prior.Role != role || prior.Region != b.Region || prior.Preset != b.Preset || prior.Area != area || prior.Cell != cell {
			return p, fmt.Errorf("another paradox battle already paid")
		}
		if e = validate(prior.Prize); e != nil {
			return p, e
		}
		return prior, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return p, e
	}
	bit := uint64(1) << uint(area*7+cell)
	if b.Visible&bit == 0 || b.Cleared&bit != 0 {
		return p, fmt.Errorf("hidden or cleared paradox node")
	}
	if cell == 3 {
		for i := byte(0); i < area; i++ {
			if b.Cleared&(uint64(1)<<uint(i*7+3)) == 0 {
				return p, fmt.Errorf("central stages must clear in order")
			}
		}
	}
	prize, e := cat.Plan(b.Region, b.Preset, area, cell)
	if e != nil {
		return p, e
	}
	if e = validate(prize); e != nil {
		return p, e
	}
	if prize.Relic {
		var pending bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM paradox_pending_relic_567 WHERE account=?)", account).Scan(&pending); e != nil || pending {
			return p, fmt.Errorf("pending relic decision")
		}
	}
	if cell == 3 {
		if b.Center == 0 {
			return p, fmt.Errorf("no central ticket")
		}
		b.Center--
	} else {
		if b.Side == 0 {
			return p, fmt.Errorf("no side ticket")
		}
		b.Side--
	}
	var token [16]byte
	if _, e = rand.Read(token[:]); e != nil {
		return p, e
	}
	p = ParadoxBattle567{hex.EncodeToString(token[:]), role, b.Region, b.Preset, area, cell, prize}
	if _, e = tx.ExecContext(ctx, "INSERT INTO paradox_paid_567 VALUES(?,?,?,?,?,?,?)", account, p.Token, role, b.Region, b.Preset, area, cell); e != nil {
		return p, e
	}
	if e = saveParadoxBattleBoard567(ctx, tx, account, b); e != nil {
		return p, e
	}
	return p, tx.Commit()
}

// Abandon consumes the already paid ticket as the original R98 path did.
func (s *Store) AbandonParadoxBattle567(ctx context.Context, role int64, cat catalog.ParadoxBattleCatalog567, token string) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	account, _, e := paradoxBattleBoard567(ctx, tx, role)
	if e != nil {
		return e
	}
	var priorRole int64
	e = tx.QueryRowContext(ctx, "SELECT role FROM paradox_abandon_567 WHERE token=? AND account=?", token, account).Scan(&priorRole)
	if e == nil {
		if priorRole != role {
			return fmt.Errorf("foreign abandon")
		}
		return tx.Commit()
	}
	if e != sql.ErrNoRows {
		return e
	}
	p, e := readParadoxPaid567(ctx, tx, account, cat)
	if e != nil || p.Role != role || p.Token != token {
		return fmt.Errorf("wrong paradox battle to abandon")
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM paradox_paid_567 WHERE account=? AND token=?", account, token); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO paradox_abandon_567 VALUES(?,?,?)", token, account, role); e != nil {
		return e
	}
	return tx.Commit()
}
func paradoxMail567(ctx context.Context, tx *sql.Tx, role int64, key string, now time.Time, att MailAttachment) error {
	raw, e := json.Marshal(MailAssets{Items: []MailAttachment{att}})
	if e != nil {
		return e
	}
	var id int64
	if e = tx.QueryRowContext(ctx, "INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'系统','悖论迷宫通关奖励',?,1,?) RETURNING id", role, now.Unix(), key).Scan(&id); e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", id, string(raw))
	return e
}

// Only the actual server-owned scene's verified final clear may call this
// candidate backend. Neither a C2396 entry nor a claimed/reported kill is a
// proof. All inputs below are revalidated against the paid snapshot and PVF.
func (s *Store) SettleParadoxBattle567(ctx context.Context, role int64, cat catalog.ParadoxBattleCatalog567, token string, loaded, cleared bool, dungeon uint32, now time.Time, lookup func(uint32) (catalog.Item, bool)) (ParadoxSettlement567, error) {
	var out ParadoxSettlement567
	if !loaded || !cleared || dungeon == 0 || len(token) != 32 || lookup == nil || now.Unix() <= 0 {
		return out, fmt.Errorf("unverified paradox clear")
	}
	if e := s.OpenMail(ctx); e != nil {
		return out, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	account, b, e := paradoxBattleBoard567(ctx, tx, role)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRowContext(ctx, "SELECT response FROM paradox_settlement_567 WHERE token=? AND account=? AND role=?", token, account, role).Scan(&raw)
	if e == nil {
		if e = json.Unmarshal(raw, &out); e != nil || out.Battle.Prize.Dungeon != dungeon {
			return out, fmt.Errorf("paradox settlement replay conflict")
		}
		out.Replay = true
		return out, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	paid, e := readParadoxPaid567(ctx, tx, account, cat)
	if e != nil || paid.Token != token || paid.Role != role || paid.Region != b.Region || paid.Preset != b.Preset || paid.Prize.Dungeon != dungeon {
		return out, fmt.Errorf("paid paradox run does not match completion")
	}
	bit := uint64(1) << uint(paid.Area*7+paid.Cell)
	if b.Visible&bit == 0 || b.Cleared&bit != 0 {
		return out, fmt.Errorf("invalid paradox completion node")
	}
	p := paid.Prize
	if p.Item != 0 {
		d, ok := lookup(p.Item)
		if !ok || d.ID != p.Item || !d.Stackable {
			return out, fmt.Errorf("source reward unavailable")
		}
		att := MailAttachment{Template: p.Item, Count: p.Quantity, Kind: d.Kind, StackLimit: d.StackLimit}
		if !(CNMail{Attachment: att}).Supported() {
			return out, fmt.Errorf("unsupported paradox reward")
		}
		lo, hi, ok := StackableSlotRange(d.Kind)
		if !ok {
			return out, fmt.Errorf("unsupported reward slot")
		}
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, "SAVEPOINT paradox_bag_567"); e != nil {
			return out, e
		}
		if _, e = placeStackable(ctx, tx, role, p.Item, p.Quantity, d.StackLimit, lo, hi, used); e != nil {
			if e.Error() != "consumable bag full" {
				return out, e
			}
			if _, e = tx.ExecContext(ctx, "ROLLBACK TO paradox_bag_567"); e != nil {
				return out, e
			}
			if e = paradoxMail567(ctx, tx, role, "paradox:"+token, now, att); e != nil {
				return out, e
			}
			out.Mailed = true
		}
		if _, e = tx.ExecContext(ctx, "RELEASE paradox_bag_567"); e != nil {
			return out, e
		}
	}
	if p.Relic {
		out.Relic = byte(randv2.IntN(7) + 1)
		if _, e = tx.ExecContext(ctx, "INSERT INTO paradox_pending_relic_567 VALUES(?,?)", account, out.Relic); e != nil {
			return out, e
		}
	}
	if p.Hunt {
		day := now.In(time.FixedZone("China", 8*3600)).Add(-6 * time.Hour).Format("2006-01-02")
		res, e := tx.ExecContext(ctx, "INSERT INTO paradox_hunt_credit_567 VALUES(?,?,1) ON CONFLICT(account) DO UPDATE SET credits=CASE WHEN day=excluded.day THEN credits+1 ELSE 1 END,day=excluded.day WHERE day<=excluded.day", account, day)
		if e != nil {
			return out, e
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return out, fmt.Errorf("stale hunt deadline")
		}
		out.HuntCredit = true
	}
	add := func(v *uint16, n uint16) error {
		if uint32(*v)+uint32(n) > 65535 {
			return fmt.Errorf("paradox reward ticket overflow")
		}
		*v += n
		return nil
	}
	if e = add(&b.Center, p.Center); e != nil {
		return out, e
	}
	if e = add(&b.Side, p.Side); e != nil {
		return out, e
	}
	if e = add(&b.Discovery, p.Discovery); e != nil {
		return out, e
	}
	b.Cleared |= bit
	if b.Cleared&paradoxCenterMask567 == paradoxCenterMask567 {
		if _, e = tx.ExecContext(ctx, "INSERT INTO paradox_region_history_567 VALUES(?,?,?,?,?) ON CONFLICT(account,region) DO UPDATE SET preset=excluded.preset,visible=excluded.visible,cleared=excluded.cleared", account, b.Region, b.Preset, b.Visible, b.Cleared); e != nil {
			return out, e
		}
		old := b.Region
		b.Region = min(b.Region+1, 49)
		b.Preset = byte(randv2.IntN(5))
		b.Visible = paradoxCenterMask567
		b.Cleared = 0
		b.Area = 0
		if b.Region != old {
			e = tx.QueryRowContext(ctx, "SELECT preset,visible,cleared FROM paradox_region_history_567 WHERE account=? AND region=?", account, b.Region).Scan(&b.Preset, &b.Visible, &b.Cleared)
			if e != nil && e != sql.ErrNoRows {
				return out, e
			}
		}
	}
	out.Battle = paid
	out.Board = b
	if e = saveParadoxBattleBoard567(ctx, tx, account, b); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM paradox_paid_567 WHERE account=? AND token=?", account, token); e != nil {
		return out, e
	}
	raw, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO paradox_settlement_567 VALUES(?,?,?,?)", token, account, role, raw); e != nil {
		return out, e
	}
	return out, tx.Commit()
}
