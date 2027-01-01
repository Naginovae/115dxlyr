package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Guild storage is a native Go projection of the imported C# guild records.
// The legacy tables remain read-only. Schema and projection are initialized in
// one transaction; a replay cannot resurrect a previously disbanded guild.
type Guild struct {
	ID, Leader, CreatedAt                  int64
	Name, Motto, About, MemberLabel        string
	Open                                   bool
	Mark, Tags                             uint32
	JoinType, MaxMembers, CargoSlots       int
	FlagID, AuraID                         uint32
	Exp, Funds, Crystal, Mileage, TodayExp int64
	TodayExpDay                            string
	StatUntil, ExpUntil                    int64
	StatLevel                              int
}
type GuildMember struct {
	CharacterID, GuildID                                int64
	Name                                                string
	Level, Profession, PackedGrowth                     byte
	ExplorerName                                        []byte
	ExplorerXP                                          int64
	Rank                                                int
	Deputy, Representative                              bool
	SignDay, Memo, Title, ContribWeek, WeeklyRewardWeek string
	WeeklyContrib, TotalContrib, LastLogin              int64
}
type GuildNPC struct {
	Name             string
	Level            int
	Finish, Contract int64
}
type GuildRank struct {
	Rank int
	Mask uint32
	Name string
}
type GuildProfile struct {
	Guild   Guild
	Member  GuildMember
	Members []GuildMember
	NPCs    []GuildNPC
	Ranks   []GuildRank
}
type AccountGuild struct {
	CharacterID   int64
	CharacterName string
	GuildID       int64
	GuildName     string
	Rank          int
}

var (
	ErrGuildPermission = errors.New("guild permission denied")
	ErrGuildConflict   = errors.New("guild state changed")
	ErrGuildCooldown   = errors.New("guild rejoin cooldown")
	ErrGuildFunds      = errors.New("insufficient gold for guild founding")
	ErrGuildInvalid    = errors.New("invalid guild request")
)

var guildSchema = []string{
	`CREATE TABLE IF NOT EXISTS guilds_v7(id INTEGER PRIMARY KEY AUTOINCREMENT,leader INTEGER NOT NULL UNIQUE,name TEXT NOT NULL UNIQUE COLLATE NOCASE,motto TEXT NOT NULL,about TEXT NOT NULL,member_label TEXT NOT NULL,open INTEGER NOT NULL CHECK(open IN (0,1)),created_at INTEGER NOT NULL,mark INTEGER NOT NULL,tags INTEGER NOT NULL,join_type INTEGER NOT NULL,max_members INTEGER NOT NULL,cargo_slots INTEGER NOT NULL,flag_id INTEGER NOT NULL,aura_id INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS guild_members_v7(character_id INTEGER PRIMARY KEY,guild_id INTEGER NOT NULL,deputy INTEGER NOT NULL,representative INTEGER NOT NULL,sign_day TEXT NOT NULL,rank INTEGER NOT NULL CHECK(rank BETWEEN 1 AND 5),memo TEXT NOT NULL,title TEXT NOT NULL,weekly_contrib INTEGER NOT NULL,total_contrib INTEGER NOT NULL,last_login INTEGER NOT NULL,contrib_week TEXT NOT NULL,weekly_reward_week TEXT NOT NULL)`,
	`CREATE INDEX IF NOT EXISTS guild_members_by_guild_v7 ON guild_members_v7(guild_id,character_id)`,
	`CREATE TABLE IF NOT EXISTS guild_hall_v7(guild_id INTEGER PRIMARY KEY,exp INTEGER NOT NULL DEFAULT 0,funds INTEGER NOT NULL DEFAULT 0,crystal INTEGER NOT NULL DEFAULT 0,today_exp INTEGER NOT NULL DEFAULT 0,today_exp_day TEXT NOT NULL DEFAULT '',mileage INTEGER NOT NULL DEFAULT 0)`,
	`CREATE TABLE IF NOT EXISTS guild_buff_v7(guild_id INTEGER PRIMARY KEY,stat_until INTEGER NOT NULL DEFAULT 0,stat_level INTEGER NOT NULL DEFAULT 1,exp_until INTEGER NOT NULL DEFAULT 0)`,
	`CREATE TABLE IF NOT EXISTS guild_npc_v7(guild_id INTEGER NOT NULL,npc TEXT NOT NULL,level INTEGER NOT NULL,finish INTEGER NOT NULL,contract INTEGER NOT NULL,PRIMARY KEY(guild_id,npc))`,
	`CREATE TABLE IF NOT EXISTS guild_npc_ext_v7(guild_id INTEGER NOT NULL,npc_id INTEGER NOT NULL,level INTEGER NOT NULL,finish INTEGER NOT NULL,contract INTEGER NOT NULL,PRIMARY KEY(guild_id,npc_id))`,
	`CREATE TABLE IF NOT EXISTS guild_rank_v7(guild_id INTEGER NOT NULL,rank INTEGER NOT NULL,mask INTEGER NOT NULL,name TEXT NOT NULL,PRIMARY KEY(guild_id,rank))`,
	`CREATE TABLE IF NOT EXISTS guild_wait_v7(character_id INTEGER PRIMARY KEY,until_day TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS guild_requests_v7(guild_id INTEGER NOT NULL,character_id INTEGER NOT NULL,invite INTEGER NOT NULL CHECK(invite IN (0,1)),PRIMARY KEY(guild_id,character_id,invite))`,
	`CREATE TABLE IF NOT EXISTS guild_request_msg_v7(guild_id INTEGER NOT NULL,character_id INTEGER NOT NULL,message TEXT NOT NULL,created_at INTEGER NOT NULL,PRIMARY KEY(guild_id,character_id))`,
	`CREATE TABLE IF NOT EXISTS guild_replay_v7(account TEXT NOT NULL,character_id INTEGER NOT NULL,request_id TEXT NOT NULL,fingerprint TEXT NOT NULL,result INTEGER NOT NULL,PRIMARY KEY(account,character_id,request_id))`,
	`CREATE TABLE IF NOT EXISTS guild_import_v7(id INTEGER PRIMARY KEY CHECK(id=1))`,
}

// Only the core runtime projection is imported here. Remaining historical
// contribution/attendance/warehouse records stay in their legacy_* tables
// until the corresponding mechanics have a Go implementation.
var guildImports = []struct{ table, insert string }{
	{"legacy_cn110_guild_r28", `INSERT INTO guilds_v7(id,leader,name,motto,about,member_label,open,created_at,mark,tags,join_type,max_members,cargo_slots,flag_id,aura_id) SELECT guild_id,leader,name,motto,about,member_label,open,created_at,mark,tags,join_type,max_members,cargo_slots,flag_id,aura_id FROM legacy_cn110_guild_r28`},
	{"legacy_cn110_guild_member_r28", `INSERT INTO guild_members_v7 SELECT character_id,guild_id,deputy,representative,sign_day,rank,memo,title,weekly_contrib,total_contrib,last_login,contrib_week,weekly_reward_week FROM legacy_cn110_guild_member_r28`},
	{"legacy_cn110_guild_hall_r30", `INSERT INTO guild_hall_v7(guild_id,exp,funds,crystal) SELECT guild_id,exp,funds,crystal FROM legacy_cn110_guild_hall_r30`},
	{"legacy_cn110_guild_hall_ext_r30", `INSERT INTO guild_hall_v7(guild_id,today_exp,today_exp_day,mileage) SELECT guild_id,today_exp,today_exp_day,mileage FROM legacy_cn110_guild_hall_ext_r30 WHERE true ON CONFLICT(guild_id) DO UPDATE SET today_exp=excluded.today_exp,today_exp_day=excluded.today_exp_day,mileage=excluded.mileage`},
	{"legacy_cn110_guild_buff_r30", `INSERT INTO guild_buff_v7 SELECT guild_id,stat_until,stat_level,exp_until FROM legacy_cn110_guild_buff_r30`},
	{"legacy_cn110_guild_npc_r30", `INSERT INTO guild_npc_v7 SELECT guild_id,npc,level,finish,contract FROM legacy_cn110_guild_npc_r30`},
	{"legacy_cn110_guild_npc_ext_r30", `INSERT INTO guild_npc_ext_v7 SELECT guild_id,npc_id,level,finish,contract FROM legacy_cn110_guild_npc_ext_r30`},
	{"legacy_cn110_guild_rank_r300", `INSERT INTO guild_rank_v7 SELECT guild_id,rank,mask,name FROM legacy_cn110_guild_rank_r300`},
	{"legacy_cn110_guild_wait_r28", `INSERT INTO guild_wait_v7 SELECT character_id,until_day FROM legacy_cn110_guild_wait_r28`},
	{"legacy_cn110_guild_request_r28", `INSERT INTO guild_requests_v7 SELECT guild_id,character_id,invite FROM legacy_cn110_guild_request_r28`},
	{"legacy_cn110_guild_request_msg_r30", `INSERT INTO guild_request_msg_v7 SELECT guild_id,character_id,message,created_at FROM legacy_cn110_guild_request_msg_r30`},
}

func guildTx(ctx context.Context, db *sql.DB) (*sql.Tx, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if err = ensureGuildTables(ctx, tx); err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}
func ensureGuildTables(ctx context.Context, tx *sql.Tx) error {
	for _, q := range guildSchema {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	var imported int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_import_v7").Scan(&imported); err != nil {
		return err
	}
	if imported != 0 {
		return nil
	}
	for _, x := range guildImports {
		var exists int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", x.table).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, x.insert); err != nil {
			return fmt.Errorf("guild legacy import %s: %w", x.table, err)
		}
	}
	checks := []string{
		`SELECT count(*) FROM guilds_v7 g LEFT JOIN characters c ON c.id=g.leader LEFT JOIN guild_members_v7 m ON m.character_id=g.leader AND m.guild_id=g.id AND m.rank=1 WHERE c.id IS NULL OR m.character_id IS NULL`,
		`SELECT count(*) FROM guild_members_v7 m LEFT JOIN characters c ON c.id=m.character_id LEFT JOIN guilds_v7 g ON g.id=m.guild_id WHERE c.id IS NULL OR g.id IS NULL OR (m.rank=1 AND g.leader<>m.character_id)`,
	}
	for _, table := range []string{"guild_hall_v7", "guild_buff_v7", "guild_npc_v7", "guild_npc_ext_v7", "guild_rank_v7", "guild_requests_v7", "guild_request_msg_v7"} {
		checks = append(checks, "SELECT count(*) FROM "+table+" x LEFT JOIN guilds_v7 g ON g.id=x.guild_id WHERE g.id IS NULL")
	}
	for _, q := range checks {
		var n int
		if err := tx.QueryRowContext(ctx, q).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return fmt.Errorf("guild legacy import contains %d orphan or inconsistent rows", n)
		}
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO guild_import_v7(id) VALUES(1)")
	return err
}
func (s *Store) PrepareGuilds(ctx context.Context) error {
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return tx.Commit()
}

func guildOwns(ctx context.Context, tx *sql.Tx, account string, role int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM characters WHERE id=? AND account=?", role, account).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return ErrGuildPermission
	}
	return nil
}
func guildDay(now time.Time) string {
	return now.In(time.FixedZone("CN", 8*60*60)).Add(-6 * time.Hour).Format("2006-01-02")
}
func guildNextDay(now time.Time) string { return guildDay(now.Add(24 * time.Hour)) }
func guildMembership(ctx context.Context, tx *sql.Tx, role int64) (int64, int, error) {
	var id int64
	var rank int
	err := tx.QueryRowContext(ctx, "SELECT guild_id,rank FROM guild_members_v7 WHERE character_id=?", role).Scan(&id, &rank)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return id, rank, err
}
func guildEligible(ctx context.Context, tx *sql.Tx, role int64, now time.Time) error {
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM characters WHERE id=?", role).Scan(&exists); err != nil {
		return err
	}
	if exists != 1 {
		return ErrGuildInvalid
	}
	id, _, err := guildMembership(ctx, tx, role)
	if err != nil {
		return err
	}
	if id != 0 {
		return ErrGuildConflict
	}
	var n int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_wait_v7 WHERE character_id=? AND until_day>?", role, guildDay(now)).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return ErrGuildCooldown
	}
	return nil
}
func guildValidText(s string, max int) bool {
	if strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	return err == nil && len(b) <= max
}

// FoundGuild takes an already authorized server-side founding plan. The fee
// must come from the server's catalog, never an untrusted request field.
type GuildFoundingPlan struct {
	RequestID, Name, PromoteMessage string
	Fee                             int64
	PermitApproved                  bool
}

func (s *Store) FoundGuild(ctx context.Context, account string, role int64, plan GuildFoundingPlan, now time.Time) (int64, error) {
	if !plan.PermitApproved || plan.RequestID == "" || plan.Name == "" || !guildValidText(plan.Name, 32) || !guildValidText(plan.PromoteMessage, 160) || plan.Fee <= 0 {
		return 0, ErrGuildInvalid
	}
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err = guildOwns(ctx, tx, account, role); err != nil {
		return 0, err
	}
	fingerprint := fmt.Sprintf("found:%q:%q:%d", plan.Name, plan.PromoteMessage, plan.Fee)
	if result, ok, e := guildReplay(ctx, tx, account, role, plan.RequestID, fingerprint); e != nil {
		return 0, e
	} else if ok {
		return result, tx.Commit()
	}
	if err = guildEligible(ctx, tx, role, now); err != nil {
		return 0, err
	}
	var n int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM guilds_v7 WHERE name=? COLLATE NOCASE", plan.Name).Scan(&n); err != nil {
		return 0, err
	}
	if n != 0 {
		return 0, ErrGuildConflict
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS wallets(character_id INTEGER PRIMARY KEY,gold INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return 0, err
	}
	r, err := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", plan.Fee, role, plan.Fee)
	if err != nil {
		return 0, err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return 0, ErrGuildFunds
	}
	r, err = tx.ExecContext(ctx, `INSERT INTO guilds_v7(leader,name,motto,about,member_label,open,created_at,mark,tags,join_type,max_members,cargo_slots,flag_id,aura_id) VALUES(?,?,?,?,?,0,?,0,0,1,300,56,0,0)`, role, plan.Name, plan.PromoteMessage, plan.PromoteMessage, "\u6210\u5458", now.Unix())
	if err != nil {
		return 0, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err = insertGuildMember(ctx, tx, role, id, 1, now); err != nil {
		return 0, err
	}
	for _, table := range []string{"guild_hall_v7", "guild_buff_v7"} {
		if _, err = tx.ExecContext(ctx, "INSERT INTO "+table+"(guild_id) VALUES(?)", id); err != nil {
			return 0, err
		}
	}
	for _, name := range []string{"stone", "coach", "alch", "mage", "engineer"} {
		if _, err = tx.ExecContext(ctx, "INSERT INTO guild_npc_v7 VALUES(?,?,1,0,0)", id, name); err != nil {
			return 0, err
		}
	}
	for i := 400001060; i <= 400001067; i++ {
		if _, err = tx.ExecContext(ctx, "INSERT INTO guild_npc_ext_v7 VALUES(?,?,1,0,0)", id, i); err != nil {
			return 0, err
		}
	}
	for i, name := range []string{"\u4f1a\u957f", "\u526f\u4f1a\u957f", "\u4f18\u79c0\u6210\u5458", "\u4e00\u822c\u6210\u5458", "\u65b0\u6210\u5458"} {
		mask := []int64{4294967295, 2097151, 0, 0, 520}[i]
		if _, err = tx.ExecContext(ctx, "INSERT INTO guild_rank_v7 VALUES(?,?,?,?)", id, i+1, mask, name); err != nil {
			return 0, err
		}
	}
	if err = storeGuildReplay(ctx, tx, account, role, plan.RequestID, fingerprint, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
func guildReplay(ctx context.Context, tx *sql.Tx, account string, role int64, key, fingerprint string) (int64, bool, error) {
	var f string
	var result int64
	err := tx.QueryRowContext(ctx, "SELECT fingerprint,result FROM guild_replay_v7 WHERE account=? AND character_id=? AND request_id=?", account, role, key).Scan(&f, &result)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if f != fingerprint {
		return 0, false, ErrGuildConflict
	}
	return result, true, nil
}
func storeGuildReplay(ctx context.Context, tx *sql.Tx, account string, role int64, key, f string, result int64) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO guild_replay_v7 VALUES(?,?,?,?,?)", account, role, key, f, result)
	return err
}
func insertGuildMember(ctx context.Context, tx *sql.Tx, role, id int64, rank int, now time.Time) error {
	rep := 0
	if rank == 1 {
		rep = 1
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO guild_members_v7 VALUES(?,?,0,?,'',?,'','',0,0,?,'','')`, role, id, rep, rank, now.Unix()); err != nil {
		return err
	}
	for _, table := range []string{"guild_requests_v7", "guild_request_msg_v7", "guild_wait_v7"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE character_id=?", role); err != nil {
			return err
		}
	}
	return nil
}
func guildJoin(ctx context.Context, tx *sql.Tx, role, id int64, now time.Time) error {
	if err := guildEligible(ctx, tx, role, now); err != nil {
		return err
	}
	var capacity, members int
	if err := tx.QueryRowContext(ctx, `SELECT max_members,(SELECT count(*) FROM guild_members_v7 WHERE guild_id=?) FROM guilds_v7 WHERE id=?`, id, id).Scan(&capacity, &members); err != nil {
		return err
	}
	if members >= capacity {
		return ErrGuildConflict
	}
	return insertGuildMember(ctx, tx, role, id, 5, now)
}

// RequestGuildJoin applies to a closed guild, or joins an open guild.
func (s *Store) RequestGuildJoin(ctx context.Context, account string, role, id int64, message string, now time.Time) (bool, error) {
	if !guildValidText(message, 512) {
		return false, ErrGuildInvalid
	}
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err = guildOwns(ctx, tx, account, role); err != nil {
		return false, err
	}
	if err = guildEligible(ctx, tx, role, now); err != nil {
		return false, err
	}
	var open bool
	var joinType int
	if err = tx.QueryRowContext(ctx, "SELECT open,join_type FROM guilds_v7 WHERE id=?", id).Scan(&open, &joinType); err != nil {
		return false, err
	}
	if joinType == 2 {
		return false, ErrGuildPermission
	}
	if open || joinType == 0 {
		if err = guildJoin(ctx, tx, role, id, now); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO guild_requests_v7 VALUES(?,?,0) ON CONFLICT DO NOTHING", id, role); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO guild_request_msg_v7 VALUES(?,?,?,?) ON CONFLICT(guild_id,character_id) DO UPDATE SET message=excluded.message,created_at=excluded.created_at", id, role, message, now.Unix()); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

// DecideGuildJoin requires a target's pending application and an officer from
// that guild. Replaying a successful approval is safe and never adds it twice.
func (s *Store) DecideGuildJoin(ctx context.Context, account string, actor, target int64, key string, approve bool, now time.Time) error {
	if key == "" || actor == target {
		return ErrGuildInvalid
	}
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = guildOwns(ctx, tx, account, actor); err != nil {
		return err
	}
	f := fmt.Sprintf("join-decision:%d:%t", target, approve)
	if _, ok, e := guildReplay(ctx, tx, account, actor, key, f); e != nil {
		return e
	} else if ok {
		return tx.Commit()
	}
	id, rank, err := guildMembership(ctx, tx, actor)
	if err != nil {
		return err
	}
	if id == 0 || rank > 2 {
		return ErrGuildPermission
	}
	var n int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_requests_v7 WHERE guild_id=? AND character_id=? AND invite=0", id, target).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return ErrGuildConflict
	}
	if approve {
		if err = guildJoin(ctx, tx, target, id, now); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, "DELETE FROM guild_requests_v7 WHERE guild_id=? AND character_id=? AND invite=0", id, target); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM guild_request_msg_v7 WHERE guild_id=? AND character_id=?", id, target); err != nil {
			return err
		}
	}
	if err = storeGuildReplay(ctx, tx, account, actor, key, f, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) LeaveGuild(ctx context.Context, account string, role int64, key string, now time.Time) error {
	if key == "" {
		return ErrGuildInvalid
	}
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = guildOwns(ctx, tx, account, role); err != nil {
		return err
	}
	if _, ok, e := guildReplay(ctx, tx, account, role, key, "leave"); e != nil {
		return e
	} else if ok {
		return tx.Commit()
	}
	id, rank, err := guildMembership(ctx, tx, role)
	if err != nil {
		return err
	}
	if id == 0 || rank == 1 {
		return ErrGuildPermission
	}
	if err = ensureGuildHallState(ctx, tx); err != nil {
		return err
	}
	for _, table := range []string{"guild_hall_benefit_v7", "guild_hall_trainer_v7"} {
		if _, err = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE guild_id=? AND character_id=?", id, role); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM guild_members_v7 WHERE character_id=?", role); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO guild_wait_v7 VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET until_day=excluded.until_day", role, guildNextDay(now)); err != nil {
		return err
	}
	if err = storeGuildReplay(ctx, tx, account, role, key, "leave", id); err != nil {
		return err
	}
	return tx.Commit()
}

// DisbandGuild requires explicit confirmation of the current guild ID. The
// receipt survives removal; replays cannot delete another guild or re-charge.
func (s *Store) DisbandGuild(ctx context.Context, account string, role, id int64, key string) error {
	if key == "" || id <= 0 {
		return ErrGuildInvalid
	}
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = guildOwns(ctx, tx, account, role); err != nil {
		return err
	}
	f := fmt.Sprintf("disband:%d", id)
	if _, ok, e := guildReplay(ctx, tx, account, role, key, f); e != nil {
		return e
	} else if ok {
		return tx.Commit()
	}
	actual, rank, err := guildMembership(ctx, tx, role)
	if err != nil {
		return err
	}
	if actual != id || rank != 1 {
		return ErrGuildPermission
	}
	var cargoExists, cargoRows int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name='guild_cargo_stack_v7'").Scan(&cargoExists); err != nil {
		return err
	}
	if cargoExists > 0 {
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_cargo_stack_v7 WHERE guild_id=?", id).Scan(&cargoRows); err != nil {
			return err
		}
		if cargoRows > 0 {
			return ErrGuildConflict
		}
	}
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name='guild_cargo_equipment_v7'").Scan(&cargoExists); err != nil {
		return err
	}
	if cargoExists > 0 {
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_cargo_equipment_v7 WHERE guild_id=?", id).Scan(&cargoRows); err != nil {
			return err
		}
		if cargoRows > 0 {
			return ErrGuildConflict
		}
	}
	// A guild with unported legacy warehouse assets cannot be disbanded here:
	// preserve access until the native cargo transaction layer is available.
	var storageTable, storedItems int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_cn110_guild_storage_item_r152'").Scan(&storageTable); err != nil {
		return err
	}
	if storageTable != 0 {
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM legacy_cn110_guild_storage_item_r152 WHERE guild_id=?", id).Scan(&storedItems); err != nil {
			return err
		}
		if storedItems != 0 {
			return ErrGuildConflict
		}
	}
	if err = ensureGuildHallState(ctx, tx); err != nil {
		return err
	}
	for _, table := range []string{"guild_hall_benefit_v7", "guild_hall_trainer_v7", "guild_members_v7", "guild_hall_v7", "guild_buff_v7", "guild_npc_v7", "guild_npc_ext_v7", "guild_rank_v7", "guild_requests_v7", "guild_request_msg_v7"} {
		if _, err = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE guild_id=?", id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM guilds_v7 WHERE id=? AND leader=?", id, role); err != nil {
		return err
	}
	if err = storeGuildReplay(ctx, tx, account, role, key, f, id); err != nil {
		return err
	}
	return tx.Commit()
}

const guildProfileQuery = `SELECT g.id,g.leader,g.name,g.motto,g.about,g.member_label,g.open,g.created_at,g.mark,g.tags,g.join_type,g.max_members,g.cargo_slots,g.flag_id,g.aura_id,COALESCE(h.exp,0),COALESCE(h.funds,0),COALESCE(h.crystal,0),COALESCE(h.mileage,0),COALESCE(h.today_exp,0),COALESCE(h.today_exp_day,''),COALESCE(b.stat_until,0),COALESCE(b.exp_until,0),COALESCE(b.stat_level,1) FROM guilds_v7 g LEFT JOIN guild_hall_v7 h ON h.guild_id=g.id LEFT JOIN guild_buff_v7 b ON b.guild_id=g.id WHERE g.id=?`

func (s *Store) GuildProfile(ctx context.Context, account string, role int64) (*GuildProfile, error) {
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = guildOwns(ctx, tx, account, role); err != nil {
		return nil, err
	}
	id, _, err := guildMembership(ctx, tx, role)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, tx.Commit()
	}
	p := new(GuildProfile)
	g := &p.Guild
	if err = tx.QueryRowContext(ctx, guildProfileQuery, id).Scan(&g.ID, &g.Leader, &g.Name, &g.Motto, &g.About, &g.MemberLabel, &g.Open, &g.CreatedAt, &g.Mark, &g.Tags, &g.JoinType, &g.MaxMembers, &g.CargoSlots, &g.FlagID, &g.AuraID, &g.Exp, &g.Funds, &g.Crystal, &g.Mileage, &g.TodayExp, &g.TodayExpDay, &g.StatUntil, &g.ExpUntil, &g.StatLevel); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.character_id,m.guild_id,c.name,m.rank,m.deputy,m.representative,m.sign_day,m.memo,m.title,m.contrib_week,m.weekly_reward_week,m.weekly_contrib,m.total_contrib,m.last_login,c.level,c.profession,c.options,c.awakening FROM guild_members_v7 m JOIN characters c ON c.id=m.character_id WHERE m.guild_id=? ORDER BY m.rank,m.character_id`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m GuildMember
		var options []byte
		var awakening byte
		if err = rows.Scan(&m.CharacterID, &m.GuildID, &m.Name, &m.Rank, &m.Deputy, &m.Representative, &m.SignDay, &m.Memo, &m.Title, &m.ContribWeek, &m.WeeklyRewardWeek, &m.WeeklyContrib, &m.TotalContrib, &m.LastLogin, &m.Level, &m.Profession, &options, &awakening); err != nil {
			rows.Close()
			return nil, err
		}
		m.PackedGrowth = (Role{Growth: CreationGrowth(options), Awakening: awakening}).PackedGrowth()
		p.Members = append(p.Members, m)
		if m.CharacterID == role {
			p.Member = m
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	explorer, err := guildHasLegacyExplorer(ctx, tx)
	if err != nil {
		return nil, err
	}
	if explorer {
		for i := range p.Members {
			m := &p.Members[i]
			err = tx.QueryRowContext(ctx, "SELECT e.name,e.earned_experience FROM legacy_character l JOIN legacy_account_explorer e ON e.account_id=l.account_id WHERE l.character_id=?", m.CharacterID).Scan(&m.ExplorerName, &m.ExplorerXP)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
			if m.CharacterID == role {
				p.Member = *m
			}
		}
	}
	rows, err = tx.QueryContext(ctx, "SELECT npc,level,finish,contract FROM guild_npc_v7 WHERE guild_id=? ORDER BY npc", id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n GuildNPC
		if err = rows.Scan(&n.Name, &n.Level, &n.Finish, &n.Contract); err != nil {
			rows.Close()
			return nil, err
		}
		p.NPCs = append(p.NPCs, n)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT rank,mask,name FROM guild_rank_v7 WHERE guild_id=? ORDER BY rank", id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r GuildRank
		if err = rows.Scan(&r.Rank, &r.Mask, &r.Name); err != nil {
			rows.Close()
			return nil, err
		}
		p.Ranks = append(p.Ranks, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return p, tx.Commit()
}
func (s *Store) AccountGuilds(ctx context.Context, account string) ([]AccountGuild, error) {
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT c.id,c.name,g.id,g.name,m.rank FROM characters c JOIN guild_members_v7 m ON m.character_id=c.id JOIN guilds_v7 g ON g.id=m.guild_id WHERE c.account=? ORDER BY c.slot`, account)
	if err != nil {
		return nil, err
	}
	var out []AccountGuild
	for rows.Next() {
		var a AccountGuild
		if err = rows.Scan(&a.CharacterID, &a.CharacterName, &a.GuildID, &a.GuildName, &a.Rank); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// GuildPersistentFourStats reproduces the old C# persistent calculation only;
// temporary client-applied trainer slots must never be added a second time.
// Activation in combat packets requires matched client-version evidence.
func (p *GuildProfile) GuildPersistentFourStats(now time.Time) int {
	if p == nil || p.Member.GuildID != p.Guild.ID {
		return 0
	}
	bonus := 0
	for _, n := range p.NPCs {
		if n.Name == "stone" && n.Level >= 1 {
			bonus = 120
			break
		}
	}
	if p.Guild.StatUntil > now.Unix() {
		bonus += 60
	}
	return bonus
}

// GuildRanking is the source-backed old C# current ranking formula. We do not
// pretend there is a historical monthly ranking snapshot when none exists.
type GuildRanking struct {
	ID                                                      int64
	Name, Leader                                            string
	Mark                                                    uint32
	MemberCount                                             uint16
	Rank                                                    int32
	Score                                                   float32
	MemberCountScore, WeeklyActiveScore, WeeklyContribScore float32
	DungeonProgressScore, ExplorerLevelScore, PvpLevelScore float32
}

func guildHasLegacyExplorer(ctx context.Context, tx *sql.Tx) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('legacy_character','legacy_account_explorer')").Scan(&n)
	return n == 2, err
}
func (s *Store) GuildRankings(ctx context.Context, now time.Time, resetDay time.Weekday) ([]GuildRanking, error) {
	tx, err := guildTx(ctx, s.db)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	local := now.In(time.FixedZone("CN", 8*60*60)).Add(-6 * time.Hour)
	delta := (int(local.Weekday()) - int(resetDay) + 7) % 7
	week := local.AddDate(0, 0, -delta).Format("2006-01-02")
	explorer, err := guildHasLegacyExplorer(ctx, tx)
	if err != nil {
		return nil, err
	}
	explorerSum := "COUNT(m.character_id)"
	joinExplorer := ""
	if explorer {
		explorerSum = "COALESCE(SUM(1+MIN(50,COALESCE(e.earned_experience,0)/1000000)),0)"
		joinExplorer = " LEFT JOIN legacy_character l ON l.character_id=m.character_id LEFT JOIN legacy_account_explorer e ON e.account_id=l.account_id"
	}
	rows, err := tx.QueryContext(ctx, `SELECT g.id,g.name,lc.name,g.mark,COUNT(m.character_id),SUM(CASE WHEN m.last_login>=? OR m.sign_day<>'' THEN 1 ELSE 0 END),COALESCE(SUM(CASE WHEN m.contrib_week='' OR m.contrib_week=? THEN m.weekly_contrib ELSE 0 END),0),COALESCE((SELECT level FROM guild_npc_v7 n WHERE n.guild_id=g.id AND n.npc='stone'),1),`+explorerSum+`,SUM(c.level) FROM guilds_v7 g JOIN characters lc ON lc.id=g.leader JOIN guild_members_v7 m ON m.guild_id=g.id JOIN characters c ON c.id=m.character_id`+joinExplorer+" GROUP BY g.id", now.Unix()-604800, week)
	if err != nil {
		return nil, err
	}
	var out []GuildRanking
	for rows.Next() {
		var r GuildRanking
		var count, active, contrib, stone, ex, levels int64
		if err = rows.Scan(&r.ID, &r.Name, &r.Leader, &r.Mark, &count, &active, &contrib, &stone, &ex, &levels); err != nil {
			rows.Close()
			return nil, err
		}
		r.MemberCount = uint16(min(max(1, count), 65535))
		r.MemberCountScore = float32(min(100, max(1, count)*10))
		r.WeeklyActiveScore = float32(min(90, max(1, active)*10))
		r.WeeklyContribScore = float32(min(1000, max(0, contrib)))
		r.DungeonProgressScore = float32(min(120, max(1, min(5, stone))*24))
		r.ExplorerLevelScore = float32(min(9450, max(1, ex)*5))
		r.PvpLevelScore = float32(min(7000, max(1, levels)))
		r.Score = r.MemberCountScore + r.WeeklyActiveScore + r.WeeklyContribScore + r.DungeonProgressScore + r.ExplorerLevelScore + r.PvpLevelScore
		out = append(out, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	for i := range out {
		out[i].Rank = int32(i + 1)
	}
	return out, tx.Commit()
}
