package characters

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type GuildSummary struct {
	ID       int64
	Name     string
	Open     bool
	JoinType int
}
type GuildApplication struct {
	CharacterID                     int64
	Name, Message                   string
	Level, Profession, PackedGrowth byte
	CreatedAt                       int64
}
type GuildExit struct {
	GuildID, TargetID     int64
	GuildName, TargetName string
	Self                  bool
}
type GuildHallNPC struct {
	ID               uint32
	Level            int
	Finish, Contract int64
}
type GuildHallBenefit struct {
	CharacterID int64
	BenefitID   uint32
	Value       uint16
	Expiry      int64
}
type GuildHallDisplay struct {
	NPCs     []GuildHallNPC
	Benefits []GuildHallBenefit
	Trainer  [16]byte
}

func (s *Store) GuildNameAvailable(ctx context.Context, account string, role int64, name string) (bool, error) {
	if name == "" || !guildValidText(name, 32) {
		return false, nil
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return false, e
	}
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM guilds_v7 WHERE name=? COLLATE NOCASE", name).Scan(&n); e != nil {
		return false, e
	}
	return n == 0, tx.Commit()
}
func (s *Store) GuildSummary(ctx context.Context, account string, role, id int64, name string) (GuildSummary, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return GuildSummary{}, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return GuildSummary{}, e
	}
	var g GuildSummary
	q := "SELECT id,name,open,join_type FROM guilds_v7 WHERE id=?"
	var param any = id
	if id == 0 {
		q = "SELECT id,name,open,join_type FROM guilds_v7 WHERE name=? COLLATE NOCASE"
		param = name
	}
	if e = tx.QueryRowContext(ctx, q, param).Scan(&g.ID, &g.Name, &g.Open, &g.JoinType); e != nil {
		return g, e
	}
	if id > 0 && name != "" && name != g.Name {
		return g, ErrGuildConflict
	}
	return g, tx.Commit()
}
func (s *Store) CancelGuildApplication(ctx context.Context, account string, role, id int64) error {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return e
	}
	for _, q := range []string{"DELETE FROM guild_requests_v7 WHERE character_id=? AND invite=0 AND (?=0 OR guild_id=?)", "DELETE FROM guild_request_msg_v7 WHERE character_id=? AND (?=0 OR guild_id=?)"} {
		if _, e = tx.ExecContext(ctx, q, role, id, id); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) GuildApplications(ctx context.Context, account string, role int64) ([]GuildApplication, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	id, rank, e := guildMembership(ctx, tx, role)
	if e != nil {
		return nil, e
	}
	if id == 0 {
		return nil, tx.Commit()
	}
	if rank > 2 {
		return nil, ErrGuildPermission
	}
	rows, e := tx.QueryContext(ctx, `SELECT r.character_id,c.name,c.level,c.profession,c.options,c.awakening,COALESCE(m.message,''),COALESCE(m.created_at,0) FROM guild_requests_v7 r JOIN characters c ON c.id=r.character_id LEFT JOIN guild_request_msg_v7 m ON m.character_id=r.character_id AND m.guild_id=r.guild_id WHERE r.guild_id=? AND r.invite=0 ORDER BY COALESCE(m.created_at,0) DESC,c.id`, id)
	if e != nil {
		return nil, e
	}
	var out []GuildApplication
	for rows.Next() {
		var a GuildApplication
		var o []byte
		var awaken byte
		if e = rows.Scan(&a.CharacterID, &a.Name, &a.Level, &a.Profession, &o, &awaken, &a.Message, &a.CreatedAt); e != nil {
			rows.Close()
			return nil, e
		}
		a.PackedGrowth = (Role{Growth: CreationGrowth(o), Awakening: awaken}).PackedGrowth()
		out = append(out, a)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}

// A scoped officer kick or self-leave, committing the identity in the same
// transaction. A client cannot use a character name to leave a different guild.
func (s *Store) ExitGuildMember(ctx context.Context, account string, role int64, target, key string, now time.Time) (GuildExit, error) {
	var out GuildExit
	if key == "" {
		return out, ErrGuildInvalid
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return out, e
	}
	if e = ensureGuildHallState(ctx, tx); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS guild_exit_receipt_v7(account TEXT NOT NULL,actor INTEGER NOT NULL,request_id TEXT NOT NULL,target TEXT NOT NULL,guild_id INTEGER NOT NULL,guild_name TEXT NOT NULL,target_id INTEGER NOT NULL,target_name TEXT NOT NULL,self INTEGER NOT NULL,PRIMARY KEY(account,actor,request_id))`); e != nil {
		return out, e
	}
	var savedTarget string
	e = tx.QueryRowContext(ctx, "SELECT target,guild_id,guild_name,target_id,target_name,self FROM guild_exit_receipt_v7 WHERE account=? AND actor=? AND request_id=?", account, role, key).Scan(&savedTarget, &out.GuildID, &out.GuildName, &out.TargetID, &out.TargetName, &out.Self)
	if e == nil {
		if savedTarget != target {
			return out, ErrGuildConflict
		}
		return out, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	id, rank, e := guildMembership(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if id == 0 {
		return out, ErrGuildPermission
	}
	out.GuildID = id
	if e = tx.QueryRowContext(ctx, "SELECT name FROM guilds_v7 WHERE id=?", id).Scan(&out.GuildName); e != nil {
		return out, e
	}
	var targetRank int
	if target == "" {
		out.Self = true
		out.TargetID = role
		targetRank = rank
		e = tx.QueryRowContext(ctx, "SELECT name FROM characters WHERE id=?", role).Scan(&out.TargetName)
	} else {
		e = tx.QueryRowContext(ctx, `SELECT c.id,c.name,m.rank FROM characters c JOIN guild_members_v7 m ON m.character_id=c.id WHERE m.guild_id=? AND c.name=?`, id, target).Scan(&out.TargetID, &out.TargetName, &targetRank)
		out.Self = out.TargetID == role
	}
	if e != nil {
		return out, e
	}
	if targetRank == 1 || (!out.Self && (rank > 2 || rank >= targetRank)) {
		return out, ErrGuildPermission
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM guild_members_v7 WHERE guild_id=? AND character_id=?", id, out.TargetID); e != nil {
		return out, e
	}
	if out.Self {
		if _, e = tx.ExecContext(ctx, "INSERT INTO guild_wait_v7 VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET until_day=excluded.until_day", role, guildNextDay(now)); e != nil {
			return out, e
		}
	}
	for _, table := range []string{"guild_hall_benefit_v7", "guild_hall_trainer_v7"} {
		if _, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE guild_id=? AND character_id=?", id, out.TargetID); e != nil {
			return out, e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO guild_exit_receipt_v7 VALUES(?,?,?,?,?,?,?,?,?)", account, role, key, target, out.GuildID, out.GuildName, out.TargetID, out.TargetName, out.Self); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// Native guild N1811 readout: no synthesized fallback NPC rows. Existing
// saved extended NPC identities and times are the authoritative list.
func (s *Store) GuildHallDisplay(ctx context.Context, account string, role int64, now time.Time) (GuildHallDisplay, error) {
	var out GuildHallDisplay
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return out, e
	}
	id, _, e := guildMembership(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if id == 0 {
		return out, ErrGuildPermission
	}
	rows, e := tx.QueryContext(ctx, "SELECT npc_id,level,finish,contract FROM guild_npc_ext_v7 WHERE guild_id=? ORDER BY npc_id", id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var n GuildHallNPC
		if e = rows.Scan(&n.ID, &n.Level, &n.Finish, &n.Contract); e != nil {
			rows.Close()
			return out, e
		}
		out.NPCs = append(out.NPCs, n)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if e = ensureGuildHallState(ctx, tx); e != nil {
		return out, e
	}
	rows, e = tx.QueryContext(ctx, "SELECT character_id,benefit_id,count_val,expire_at FROM guild_hall_benefit_v7 WHERE guild_id=? AND character_id IN (0,?) AND (expire_at=0 OR expire_at>?) ORDER BY character_id,benefit_id", id, role, now.Unix())
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var b GuildHallBenefit
		if e = rows.Scan(&b.CharacterID, &b.BenefitID, &b.Value, &b.Expiry); e != nil {
			rows.Close()
			return out, e
		}
		out.Benefits = append(out.Benefits, b)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	rows, e = tx.QueryContext(ctx, "SELECT slot_index,state FROM guild_hall_trainer_v7 WHERE guild_id=? AND character_id=?", id, role)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var index int
		var state byte
		if e = rows.Scan(&index, &state); e != nil {
			rows.Close()
			return out, e
		}
		if index >= 0 && index < 16 && state <= 3 {
			out.Trainer[index] = state
		} else {
			rows.Close()
			return out, fmt.Errorf("unknown saved trainer slot")
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, npc := range out.NPCs {
		if npc.ID == guildTrainerNPC567 {
			out.Trainer = guildTrainerStates567(out.Trainer, npc, now)
			break
		}
	}
	return out, tx.Commit()
}

// This independent version marker supports profiles already opened by the
// first guild patch without resurrecting removed memberships.
func ensureGuildHallState(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS guild_hall_benefit_v7(guild_id INTEGER NOT NULL,character_id INTEGER NOT NULL,benefit_id INTEGER NOT NULL,count_val INTEGER NOT NULL,expire_at INTEGER NOT NULL,PRIMARY KEY(guild_id,character_id,benefit_id))`,
		`CREATE TABLE IF NOT EXISTS guild_hall_trainer_v7(guild_id INTEGER NOT NULL,character_id INTEGER NOT NULL,slot_index INTEGER NOT NULL,state INTEGER NOT NULL,PRIMARY KEY(guild_id,character_id,slot_index))`,
		`CREATE TABLE IF NOT EXISTS guild_hall_import_v7(id INTEGER PRIMARY KEY CHECK(id=1))`,
	} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	var done int
	if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_hall_import_v7").Scan(&done); e != nil {
		return e
	}
	if done != 0 {
		return nil
	}
	imports := []struct{ table, sql string }{
		{"legacy_cn110_guild_benefit_r30", `INSERT INTO guild_hall_benefit_v7 SELECT l.guild_id,l.character_id,l.benefit_id,l.count_val,l.expire_at FROM legacy_cn110_guild_benefit_r30 l JOIN guilds_v7 g ON g.id=l.guild_id WHERE l.character_id=0 OR EXISTS(SELECT 1 FROM guild_members_v7 m WHERE m.character_id=l.character_id AND m.guild_id=l.guild_id)`},
		{"legacy_cn110_guild_trainer_buff_r30", `INSERT INTO guild_hall_trainer_v7 SELECT l.guild_id,l.character_id,l.slot_index,l.state FROM legacy_cn110_guild_trainer_buff_r30 l JOIN guild_members_v7 m ON m.character_id=l.character_id AND m.guild_id=l.guild_id`},
	}
	for _, i := range imports {
		var exists int
		if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", i.table).Scan(&exists); e != nil {
			return e
		}
		if exists != 0 {
			if _, e := tx.ExecContext(ctx, i.sql); e != nil {
				return fmt.Errorf("import %s: %w", i.table, e)
			}
		}
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO guild_hall_import_v7 VALUES(1)")
	return e
}

type GuildSearchRow struct {
	ID                  int64
	Name, Leader, About string
	Members             uint16
	Exp, Mark, Tags     uint32
	Stone, JoinType     byte
	Open                bool
}
type GuildPending struct {
	GuildSearchRow
	Message string
}
type GuildAccountCharacter struct {
	Name, GuildName string
	Representative  bool
}

const guildSearchColumns = `g.id,g.name,lc.name,g.about,(SELECT count(*) FROM guild_members_v7 m WHERE m.guild_id=g.id),COALESCE(h.exp,0),g.mark,g.tags,COALESCE((SELECT level FROM guild_npc_v7 n WHERE n.guild_id=g.id AND n.npc='stone'),1),g.join_type,g.open`
const guildSearchFrom = ` FROM guilds_v7 g JOIN characters lc ON lc.id=g.leader LEFT JOIN guild_hall_v7 h ON h.guild_id=g.id `

func scanGuildSearchRow(row interface{ Scan(...any) error }, r *GuildSearchRow, extra ...any) error {
	field := []any{&r.ID, &r.Name, &r.Leader, &r.About, &r.Members, &r.Exp, &r.Mark, &r.Tags, &r.Stone, &r.JoinType, &r.Open}
	return row.Scan(append(field, extra...)...)
}
func (s *Store) SearchGuilds(ctx context.Context, account string, role int64, name string) ([]GuildSearchRow, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT "+guildSearchColumns+guildSearchFrom+"WHERE instr(lower(g.name),lower(?))>0 OR ?='' ORDER BY g.id LIMIT 20", name, name)
	if e != nil {
		return nil, e
	}
	var out []GuildSearchRow
	for rows.Next() {
		var r GuildSearchRow
		if e = scanGuildSearchRow(rows, &r); e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
func (s *Store) GuildSearchDetail(ctx context.Context, account string, role, id int64, name string) (*GuildSearchRow, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	q := "SELECT " + guildSearchColumns + guildSearchFrom + "WHERE g.id=?"
	var arg any = id
	if id == 0 {
		q = "SELECT " + guildSearchColumns + guildSearchFrom + "WHERE g.name=? COLLATE NOCASE"
		arg = name
	}
	var r GuildSearchRow
	e = scanGuildSearchRow(tx.QueryRowContext(ctx, q, arg), &r)
	if e == sql.ErrNoRows {
		return nil, tx.Commit()
	}
	if e != nil {
		return nil, e
	}
	return &r, tx.Commit()
}
func (s *Store) PendingGuild(ctx context.Context, account string, role int64) (*GuildPending, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	var p GuildPending
	q := "SELECT " + guildSearchColumns + ",COALESCE(msg.message,'')" + guildSearchFrom + "JOIN guild_requests_v7 r ON r.guild_id=g.id LEFT JOIN guild_request_msg_v7 msg ON msg.guild_id=r.guild_id AND msg.character_id=r.character_id WHERE r.character_id=? AND r.invite=0 ORDER BY COALESCE(msg.created_at,0) DESC,g.id LIMIT 1"
	e = scanGuildSearchRow(tx.QueryRowContext(ctx, q, role), &p.GuildSearchRow, &p.Message)
	if e == sql.ErrNoRows {
		return nil, tx.Commit()
	}
	if e != nil {
		return nil, e
	}
	return &p, tx.Commit()
}
func (s *Store) GuildAccountCharacters(ctx context.Context, account string, role int64) ([]GuildAccountCharacter, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, `SELECT c.name,COALESCE(g.name,''),COALESCE(m.representative,0) FROM characters c LEFT JOIN guild_members_v7 m ON m.character_id=c.id LEFT JOIN guilds_v7 g ON g.id=m.guild_id WHERE c.account=? ORDER BY c.id`, account)
	if e != nil {
		return nil, e
	}
	var out []GuildAccountCharacter
	for rows.Next() {
		var r GuildAccountCharacter
		if e = rows.Scan(&r.Name, &r.GuildName, &r.Representative); e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}

type GuildActorIdentity struct {
	ID   uint32
	Name string
	Mark uint32
	Rank byte
}

func (s *Store) GuildActorIdentity(ctx context.Context, account string, role int64) (GuildActorIdentity, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return GuildActorIdentity{}, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return GuildActorIdentity{}, e
	}
	var out GuildActorIdentity
	e = tx.QueryRowContext(ctx, `SELECT g.id,g.name,g.mark,m.rank FROM guilds_v7 g JOIN guild_members_v7 m ON m.guild_id=g.id WHERE m.character_id=?`, role).Scan(&out.ID, &out.Name, &out.Mark, &out.Rank)
	if e == sql.ErrNoRows {
		return GuildActorIdentity{}, tx.Commit()
	}
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
