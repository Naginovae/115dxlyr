package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

type GuildProgressResult struct {
	Applied                 bool
	Replayed                bool
	GuildID                 int64
	Coins                   uint32
	WeeklyReward            bool
	BagChanged, MailChanged bool
	Pending                 int
}
type GuildMileageEntry struct {
	At             int64
	Name           string
	Action         byte
	Delta, Balance int64
}

var ErrGuildNPCBusy = errors.New("guild NPC upgrading")
var ErrGuildNPCCondition = errors.New("guild NPC level requirement")
var ErrGuildRewardPending = errors.New("guild reward deferred")

func guildProgressState(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS guild_progress_import_v7(id INTEGER PRIMARY KEY CHECK(id=1))`,
		`CREATE TABLE IF NOT EXISTS guild_contrib_receipt_v7(character_id INTEGER NOT NULL,receipt_key TEXT NOT NULL,guild_id INTEGER NOT NULL,contrib INTEGER NOT NULL,exp INTEGER NOT NULL,funds INTEGER NOT NULL,crystal INTEGER NOT NULL,coins INTEGER NOT NULL,created_at INTEGER NOT NULL,PRIMARY KEY(character_id,receipt_key))`,
		`CREATE TABLE IF NOT EXISTS guild_sign_receipt_v7(character_id INTEGER NOT NULL,day TEXT NOT NULL,guild_id INTEGER NOT NULL,created_at INTEGER NOT NULL,PRIMARY KEY(character_id,day))`,
		`CREATE TABLE IF NOT EXISTS guild_visit_v7(guild_id INTEGER NOT NULL,character_id INTEGER NOT NULL,day TEXT NOT NULL,visited_at INTEGER NOT NULL,PRIMARY KEY(guild_id,character_id,day))`,
		`CREATE TABLE IF NOT EXISTS guild_mileage_log_v7(log_id INTEGER PRIMARY KEY AUTOINCREMENT,guild_id INTEGER NOT NULL,character_id INTEGER NOT NULL,char_name TEXT NOT NULL,action INTEGER NOT NULL,delta INTEGER NOT NULL,balance INTEGER NOT NULL,at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS guild_weekly_reward_v7(character_id INTEGER NOT NULL,week TEXT NOT NULL,PRIMARY KEY(character_id,week))`,
		`CREATE TABLE IF NOT EXISTS guild_pending_reward_v7(character_id INTEGER NOT NULL,reward_key TEXT NOT NULL,template INTEGER NOT NULL,count INTEGER NOT NULL,created_at INTEGER NOT NULL,PRIMARY KEY(character_id,reward_key))`,
	} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	var done int
	if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_progress_import_v7").Scan(&done); e != nil {
		return e
	}
	if done != 0 {
		return nil
	}
	for _, v := range []struct{ table, sql string }{
		{"legacy_cn110_guild_contrib_receipt_r30", `INSERT INTO guild_contrib_receipt_v7 SELECT character_id,receipt_key,guild_id,contrib,exp,funds,crystal,coins,created_at FROM legacy_cn110_guild_contrib_receipt_r30`},
		{"legacy_cn110_guild_sign_receipt_r100", `INSERT OR IGNORE INTO guild_sign_receipt_v7 SELECT character_id,sign_day,guild_id,committed_at FROM legacy_cn110_guild_sign_receipt_r100`},
		{"legacy_cn110_guild_visit_r300", `INSERT INTO guild_visit_v7 SELECT guild_id,character_id,day,visited_at FROM legacy_cn110_guild_visit_r300`},
		{"legacy_cn110_guild_mileage_log_r30", `INSERT INTO guild_mileage_log_v7 SELECT log_id,guild_id,character_id,char_name,action,delta,balance,at FROM legacy_cn110_guild_mileage_log_r30`},
	} {
		var exists int
		if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name=? AND type='table'", v.table).Scan(&exists); e != nil {
			return e
		}
		if exists != 0 {
			if _, e := tx.ExecContext(ctx, v.sql); e != nil {
				return fmt.Errorf("guild progress import %s: %w", v.table, e)
			}
		}
	}
	if _, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO guild_weekly_reward_v7 SELECT character_id,weekly_reward_week FROM guild_members_v7 WHERE weekly_reward_week<>''"); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO guild_progress_import_v7 VALUES(1)")
	return e
}
func guildWeek(now time.Time, reset time.Weekday) string {
	t := now.In(time.FixedZone("CN", 8*60*60)).Add(-6 * time.Hour)
	return t.AddDate(0, 0, -((int(t.Weekday()) - int(reset) + 7) % 7)).Format("2006-01-02")
}
func guildSettleNPCs(ctx context.Context, tx *sql.Tx, id int64, now time.Time) error {
	// Source has two persisted projections for named NPCs; settle each timer
	// exactly once and reject an inconsistent pair instead of choosing one.
	var mismatch int
	if e := tx.QueryRowContext(ctx, `SELECT count(*) FROM guild_npc_v7 a JOIN guild_npc_ext_v7 b ON b.guild_id=a.guild_id AND b.npc_id=CASE a.npc WHEN 'stone' THEN 400001060 WHEN 'coach' THEN 400001064 WHEN 'alch' THEN 400001065 WHEN 'mage' THEN 400001066 WHEN 'engineer' THEN 400001067 ELSE 0 END WHERE a.guild_id=? AND (a.level<>b.level OR a.finish<>b.finish OR a.contract<>b.contract)`, id).Scan(&mismatch); e != nil {
		return e
	}
	if mismatch != 0 {
		return fmt.Errorf("inconsistent guild NPC projections")
	}
	if _, e := tx.ExecContext(ctx, `UPDATE guild_npc_v7 SET level=MIN(level+1,CASE npc WHEN 'stone' THEN 5 ELSE 4 END),finish=0 WHERE guild_id=? AND finish>0 AND finish<=?`, id, now.Unix()); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, `UPDATE guild_npc_ext_v7 SET level=MIN(level+1,CASE WHEN npc_id<=400001063 THEN 5 ELSE 4 END),finish=0 WHERE guild_id=? AND finish>0 AND finish<=?`, id, now.Unix())
	return e
}
func guildNPCKey(npc uint32) string {
	return map[uint32]string{400001060: "stone", 400001064: "coach", 400001065: "alch", 400001066: "mage", 400001067: "engineer"}[npc]
}
func guildNPCRead(ctx context.Context, tx *sql.Tx, id int64, npc uint32) (GuildHallNPC, error) {
	n := GuildHallNPC{ID: npc}
	e := tx.QueryRowContext(ctx, "SELECT level,finish,contract FROM guild_npc_ext_v7 WHERE guild_id=? AND npc_id=?", id, npc).Scan(&n.Level, &n.Finish, &n.Contract)
	return n, e
}
func guildUpdateNPC(ctx context.Context, tx *sql.Tx, id int64, n GuildHallNPC) error {
	r, e := tx.ExecContext(ctx, "UPDATE guild_npc_ext_v7 SET level=?,finish=?,contract=? WHERE guild_id=? AND npc_id=?", n.Level, n.Finish, n.Contract, id, n.ID)
	if e != nil {
		return e
	}
	if count, _ := r.RowsAffected(); count != 1 {
		return ErrGuildConflict
	}
	if key := guildNPCKey(n.ID); key != "" {
		r, e = tx.ExecContext(ctx, "UPDATE guild_npc_v7 SET level=?,finish=?,contract=? WHERE guild_id=? AND npc=?", n.Level, n.Finish, n.Contract, id, key)
		if e != nil {
			return e
		}
		if count, _ := r.RowsAffected(); count != 1 {
			return ErrGuildConflict
		}
	}
	return nil
}
func guildMileage(ctx context.Context, tx *sql.Tx, id, role int64, action byte, delta, balance int64, now time.Time) error {
	if _, e := tx.ExecContext(ctx, "INSERT INTO guild_mileage_log_v7(guild_id,character_id,char_name,action,delta,balance,at) SELECT ?,id,name,?,?,?,? FROM characters WHERE id=?", id, action, delta, balance, now.Unix(), role); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, `DELETE FROM guild_mileage_log_v7 WHERE guild_id=? AND log_id NOT IN(SELECT log_id FROM guild_mileage_log_v7 WHERE guild_id=? ORDER BY log_id DESC LIMIT 100)`, id, id)
	return e
}
func guildQueueReward(ctx context.Context, tx *sql.Tx, role int64, key string, item catalog.Item, count uint32, now time.Time) error {
	if !item.Stackable || item.ID == 0 || count == 0 || key == "" {
		return ErrGuildInvalid
	}
	r, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO guild_pending_reward_v7 VALUES(?,?,?,?,?)", role, key, item.ID, count, now.Unix())
	if e != nil {
		return e
	}
	if n, _ := r.RowsAffected(); n == 0 {
		var tpl, old uint32
		if e = tx.QueryRowContext(ctx, "SELECT template,count FROM guild_pending_reward_v7 WHERE character_id=? AND reward_key=?", role, key).Scan(&tpl, &old); e != nil {
			return e
		}
		if tpl != item.ID || old != count {
			return ErrGuildConflict
		}
	}
	return nil
}
func guildTryDeliver(ctx context.Context, tx *sql.Tx, role int64, key string, item catalog.Item, count uint32, created int64) (bool, bool, error) {
	low, hi, ok := catalog.StackableSlotRange(item.Kind)
	if !ok || !item.Stackable {
		return false, false, ErrGuildInvalid
	}
	limit := catalog.EffectiveStackLimit(item.StackLimit)
	if _, e := tx.ExecContext(ctx, "SAVEPOINT guild_reward_bag"); e != nil {
		return false, false, e
	}
	_, e := grantQuestStack(ctx, tx, role, item.ID, count, limit, [2]uint16{low, hi})
	if e == nil {
		if _, e = tx.ExecContext(ctx, "RELEASE guild_reward_bag"); e != nil {
			return false, false, e
		}
		return true, false, nil
	}
	if _, x := tx.ExecContext(ctx, "ROLLBACK TO guild_reward_bag"); x != nil {
		return false, false, x
	}
	if _, x := tx.ExecContext(ctx, "RELEASE guild_reward_bag"); x != nil {
		return false, false, x
	}
	if !strings.Contains(e.Error(), "consumable bag full") {
		return false, false, e
	}
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM mail_text_v106 WHERE recipient_id=? AND state<>0", role).Scan(&n); e != nil {
		return false, false, e
	}
	if n >= 255 {
		return false, false, ErrGuildRewardPending
	}
	// One native envelope per stack, preserving actual item limit. If a very
	// large reward cannot fit all remaining mail slots, keep the entire award
	// pending rather than silently losing the undelivered portion.
	remaining := count
	envelopes := (uint64(count) + uint64(limit) - 1) / uint64(limit)
	if envelopes > uint64(255-n) {
		return false, false, ErrGuildRewardPending
	}
	for i := 0; remaining > 0; i++ {
		take := min(remaining, limit)
		remaining -= take
		payload, e := json.Marshal(MailAssets{Items: []MailAttachment{{Template: item.ID, Count: take, Kind: item.Kind, StackLimit: limit}}})
		if e != nil {
			return false, false, e
		}
		receipt := fmt.Sprintf("guild-delivery:%d:%s:%d", role, key, i)
		var mailID int64
		e = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'Guild','Guild reward',?,1,?) RETURNING id`, role, created, receipt).Scan(&mailID)
		if e != nil {
			return false, false, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", mailID, string(payload)); e != nil {
			return false, false, e
		}
	}
	return false, true, nil
}
func guildDrainRewards(ctx context.Context, tx *sql.Tx, role int64, r *catalog.GuildProgressRules, out *GuildProgressResult) error {
	rows, e := tx.QueryContext(ctx, "SELECT reward_key,template,count,created_at FROM guild_pending_reward_v7 WHERE character_id=? ORDER BY created_at,reward_key", role)
	if e != nil {
		return e
	}
	type pending struct {
		key         string
		item, count uint32
		created     int64
	}
	var list []pending
	for rows.Next() {
		var x pending
		if e = rows.Scan(&x.key, &x.item, &x.count, &x.created); e != nil {
			rows.Close()
			return e
		}
		list = append(list, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, x := range list {
		item, ok := r.RewardItems[x.item]
		if !ok {
			return fmt.Errorf("guild pending reward %d no longer in catalog", x.item)
		}
		if _, deferred := r.DeferredRewards[x.item]; deferred {
			out.Pending++
			continue
		}
		bag, mail, e := guildTryDeliver(ctx, tx, role, x.key, item, x.count, x.created)
		if errors.Is(e, ErrGuildRewardPending) {
			out.Pending++
			continue
		}
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM guild_pending_reward_v7 WHERE character_id=? AND reward_key=?", role, x.key); e != nil {
			return e
		}
		out.BagChanged = out.BagChanged || bag
		out.MailChanged = out.MailChanged || mail
	}
	return nil
}
func guildOutstandingCoins(ctx context.Context, tx *sql.Tx, role int64) (uint64, error) {
	var qty uint64
	if e := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(quantity),0) FROM stackable_items WHERE character_id=? AND template=?", role, catalog.GuildCoinID).Scan(&qty); e != nil {
		return 0, e
	}
	var pending uint64
	if e := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(count),0) FROM guild_pending_reward_v7 WHERE character_id=? AND template=?", role, catalog.GuildCoinID).Scan(&pending); e != nil {
		return 0, e
	}
	qty += pending
	rows, e := tx.QueryContext(ctx, `SELECT a.payload FROM mail_assets_v109 a JOIN mail_text_v106 m ON m.id=a.mail_id WHERE m.recipient_id=? AND m.state<>0 AND a.claimed=0`, role)
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var assets MailAssets
		if e = rows.Scan(&raw); e != nil {
			return 0, e
		}
		if e = json.Unmarshal([]byte(raw), &assets); e != nil {
			return 0, e
		}
		for _, v := range assets.Items {
			if v.Template == catalog.GuildCoinID {
				qty += uint64(v.Count)
			}
		}
	}
	return qty, rows.Err()
}
func (s *Store) RecordGuildAttendance(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, now time.Time) (GuildProgressResult, error) {
	return s.guildGrant(ctx, account, role, r, "attendance:"+guildDay(now), catalog.GuildGrant{Contrib: 100, Exp: 1000, Funds: 10000, Crystal: 1, Mileage: 10, Coins: 50}, true, now)
}
func (s *Store) RecordGuildClear(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, kind, run string, now time.Time) (GuildProgressResult, error) {
	if r == nil || run == "" {
		return GuildProgressResult{}, ErrGuildInvalid
	}
	grant, e := r.GrantForClear(kind)
	if e != nil {
		return GuildProgressResult{}, e
	}
	return s.guildGrant(ctx, account, role, r, "clear:"+kind+":"+run, grant, false, now)
}
func (s *Store) guildGrant(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, key string, grant catalog.GuildGrant, attendance bool, now time.Time) (GuildProgressResult, error) {
	var out GuildProgressResult
	if r == nil || role <= 0 || key == "" || now.Unix() <= 0 {
		return out, ErrGuildInvalid
	}
	if e := s.OpenMail(ctx); e != nil {
		return out, e
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return out, e
	}
	if e = guildProgressState(ctx, tx); e != nil {
		return out, e
	}
	id, _, e := guildMembership(ctx, tx, role)
	if e != nil {
		return out, e
	}
	out.GuildID = id
	if id == 0 {
		if e = guildDrainRewards(ctx, tx, role, r, &out); e != nil {
			return out, e
		}
		return out, tx.Commit()
	}
	if e = guildSettleNPCs(ctx, tx, id, now); e != nil {
		return out, e
	}
	day, week := guildDay(now), guildWeek(now, r.WeeklyResetDay)
	var savedDay, savedWeek, rewardWeek string
	var weekly, total int64
	if e = tx.QueryRowContext(ctx, "SELECT sign_day,contrib_week,weekly_reward_week,weekly_contrib,total_contrib FROM guild_members_v7 WHERE guild_id=? AND character_id=?", id, role).Scan(&savedDay, &savedWeek, &rewardWeek, &weekly, &total); e != nil {
		return out, e
	}
	if attendance {
		if _, e = tx.ExecContext(ctx, "UPDATE guild_members_v7 SET last_login=? WHERE character_id=?", now.Unix(), role); e != nil {
			return out, e
		}
		// Do not award login twice after role exit/rejoin or older imported day.
		var signed int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_sign_receipt_v7 WHERE character_id=? AND day>=?", role, day).Scan(&signed); e != nil {
			return out, e
		}
		if savedDay >= day || signed != 0 {
			if e = guildDrainRewards(ctx, tx, role, r, &out); e != nil {
				return out, e
			}
			return out, tx.Commit()
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO guild_sign_receipt_v7 VALUES(?,?,?,?)", role, day, id, now.Unix()); e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, "UPDATE guild_members_v7 SET sign_day=? WHERE character_id=?", day, role); e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO guild_visit_v7 VALUES(?,?,?,?)", id, role, day, now.Unix()); e != nil {
			return out, e
		}
	} else {
		res, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO guild_contrib_receipt_v7 VALUES(?,?,?,?,?,?,?,?,?)", role, key, id, grant.Contrib, grant.Exp, grant.Funds, grant.Crystal, grant.Coins, now.Unix())
		if e != nil {
			return out, e
		}
		if count, _ := res.RowsAffected(); count == 0 {
			if e = guildDrainRewards(ctx, tx, role, r, &out); e != nil {
				return out, e
			}
			return out, tx.Commit()
		}
	}
	stone, e := guildNPCRead(ctx, tx, id, 400001060)
	if e != nil {
		return out, e
	}
	if stone.Level < 1 || stone.Level > 5 {
		return out, ErrGuildInvalid
	}
	ix := stone.Level - 1
	var exp, funds, crystal, mileage, todayExp int64
	var expDay string
	if e = tx.QueryRowContext(ctx, "SELECT exp,funds,crystal,mileage,today_exp,today_exp_day FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&exp, &funds, &crystal, &mileage, &todayExp, &expDay); e != nil {
		return out, e
	}
	exp = min(int64(math.MaxInt32), exp+int64(grant.Exp))
	funds = min(max(funds, int64(r.FundsCap[ix])), funds+int64(grant.Funds))
	crystal = min(max(crystal, int64(r.MaxCrystal)), crystal+int64(grant.Crystal))
	mileage = min(int64(math.MaxInt32), mileage+int64(grant.Mileage))
	if expDay != day {
		todayExp = 0
	}
	todayExp = min(int64(math.MaxInt32), todayExp+int64(grant.Exp))
	if _, e = tx.ExecContext(ctx, "UPDATE guild_hall_v7 SET exp=?,funds=?,crystal=?,mileage=?,today_exp=?,today_exp_day=? WHERE guild_id=?", exp, funds, crystal, mileage, todayExp, day, id); e != nil {
		return out, e
	}
	if savedWeek != "" && savedWeek != week {
		weekly = 0
	}
	capWeek := int64(r.WeeklyCap[ix])
	if attendance {
		capWeek = math.MaxInt32
	}
	weekly = min(max(weekly, capWeek), weekly+int64(grant.Contrib))
	total = min(int64(math.MaxUint32), total+int64(grant.Contrib))
	if weekly >= int64(r.WeeklyContribAim) && rewardWeek != week {
		// Reward receipt persists even if both bag and mailbox are temporarily
		// full. An earned box can never be marked claimed without durable escrow.
		item, ok := r.RewardItems[r.WeeklyRewardID]
		if !ok {
			return out, ErrGuildInvalid
		}
		receipt, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO guild_weekly_reward_v7 VALUES(?,?)", role, week)
		if e != nil {
			return out, e
		}
		if n, _ := receipt.RowsAffected(); n == 1 {
			if e = guildQueueReward(ctx, tx, role, "weekly:"+week, item, r.WeeklyRewardCount, now); e != nil {
				return out, e
			}
			out.WeeklyReward = true
		}
		rewardWeek = week
	}
	if _, e = tx.ExecContext(ctx, "UPDATE guild_members_v7 SET weekly_contrib=?,total_contrib=?,contrib_week=?,weekly_reward_week=?,last_login=? WHERE character_id=? AND guild_id=?", weekly, total, week, rewardWeek, now.Unix(), role, id); e != nil {
		return out, e
	}
	if grant.Contrib > 0 || grant.Mileage > 0 {
		action := byte(2)
		if attendance {
			action = 1
		}
		if e = guildMileage(ctx, tx, id, role, action, int64(max(grant.Contrib, grant.Mileage)), mileage, now); e != nil {
			return out, e
		}
	}
	if attendance && r.NPCBonusHours > 0 {
		for _, table := range []string{"guild_npc_v7", "guild_npc_ext_v7"} {
			if _, e = tx.ExecContext(ctx, "UPDATE "+table+" SET finish=MAX(?,finish-?) WHERE guild_id=? AND finish>?", now.Unix(), int64(r.NPCBonusHours)*3600, id, now.Unix()); e != nil {
				return out, e
			}
		}
		if e = guildSettleNPCs(ctx, tx, id, now); e != nil {
			return out, e
		}
	}
	owned, e := guildOutstandingCoins(ctx, tx, role)
	if e != nil {
		return out, e
	}
	cap := uint64(r.CoinCap[ix])
	if owned < cap && grant.Coins > 0 {
		give := uint32(min(cap-owned, uint64(grant.Coins)))
		item, ok := r.RewardItems[catalog.GuildCoinID]
		if !ok {
			return out, ErrGuildInvalid
		}
		if e = guildQueueReward(ctx, tx, role, key+":coin", item, give, now); e != nil {
			return out, e
		}
		out.Coins = give
	}
	if e = guildDrainRewards(ctx, tx, role, r, &out); e != nil {
		return out, e
	}
	out.Applied = true
	return out, tx.Commit()
}

func (s *Store) GuildMileageHistory(ctx context.Context, account string, role int64) ([]GuildMileageEntry, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	if e = guildProgressState(ctx, tx); e != nil {
		return nil, e
	}
	id, _, e := guildMembership(ctx, tx, role)
	if e != nil {
		return nil, e
	}
	if id == 0 {
		return nil, tx.Commit()
	}
	rows, e := tx.QueryContext(ctx, "SELECT at,char_name,action,delta,balance FROM guild_mileage_log_v7 WHERE guild_id=? ORDER BY log_id DESC LIMIT 50", id)
	if e != nil {
		return nil, e
	}
	var out []GuildMileageEntry
	for rows.Next() {
		var x GuildMileageEntry
		if e = rows.Scan(&x.At, &x.Name, &x.Action, &x.Delta, &x.Balance); e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
func (s *Store) GuildAttendanceNames(ctx context.Context, account string, role int64, now time.Time) ([]string, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	id, _, e := guildMembership(ctx, tx, role)
	if e != nil {
		return nil, e
	}
	if id == 0 {
		return nil, tx.Commit()
	}
	rows, e := tx.QueryContext(ctx, `SELECT c.name FROM guild_members_v7 m JOIN characters c ON c.id=m.character_id WHERE m.guild_id=? AND m.sign_day=? ORDER BY c.id`, id, guildDay(now))
	if e != nil {
		return nil, e
	}
	var names []string
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil {
			rows.Close()
			return nil, e
		}
		names = append(names, n)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return names, tx.Commit()
}
