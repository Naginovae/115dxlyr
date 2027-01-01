package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Standalone world-boss settlement core. Only a server-authenticated future
// scene handler may call admission/damage/settlement; no GM or raw packet
// award endpoint is exposed. Stored attempts freeze actual roster and score.
type WorldBossAdmissionMember struct {
	Role       int64
	Connection string
	Fame       uint32
}
type WorldBossMember struct {
	Role                int64
	Account, Connection string
	Job, Growth         byte
}
type WorldBossRun struct {
	ID, Week, Day                     string
	Dungeon, ClearMap                 uint32
	Rotation, Mode                    int
	Practice, Verified                bool
	ContributionOnly                  bool
	Start, Ready, Deadline, Completed time.Time
	Damage                            uint64
	CoinsUsed                         uint32
	Members                           []WorldBossMember
}
type WorldBossRank struct {
	Best             WorldBossRun
	TotalDamage      uint64
	Rank, Population int
}

func (s *Store) OpenWorldBoss(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS worldboss_runs567(id TEXT PRIMARY KEY,payload TEXT NOT NULL,verified INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS worldboss_rewards567(key TEXT PRIMARY KEY,account TEXT NOT NULL,role INTEGER NOT NULL,created INTEGER NOT NULL,assets TEXT NOT NULL,delivered INTEGER NOT NULL DEFAULT 0)`)
	return err
}
func worldBossRun(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (WorldBossRun, error) {
	var r WorldBossRun
	var raw string
	e := q.QueryRowContext(ctx, `SELECT payload FROM worldboss_runs567 WHERE id=?`, id).Scan(&raw)
	if e != nil {
		return r, e
	}
	e = json.Unmarshal([]byte(raw), &r)
	return r, e
}
func putWorldBossRun(ctx context.Context, tx *sql.Tx, r WorldBossRun) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE worldboss_runs567 SET payload=?,verified=? WHERE id=?`, string(b), r.Verified, r.ID)
	return err
}
func (s *Store) BeginWorldBoss(ctx context.Context, rules *catalog.WorldBossRule, id string, dungeon uint32, members []WorldBossAdmissionMember, now time.Time) (WorldBossRun, error) {
	var r WorldBossRun
	rot, mode, practice, ok := rules.Dungeon(dungeon)
	if !ok || strings.TrimSpace(id) == "" || now.IsZero() || len(members) == 0 || len(members) > 4 || mode == 0 && len(members) != 1 {
		return r, fmt.Errorf("invalid world boss admission")
	}
	// Explicit catalog dungeon selection is permitted by the original party flow.
	if err := s.OpenWorldBoss(ctx); err != nil {
		return r, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	r = WorldBossRun{ID: id, Dungeon: dungeon, ClearMap: rot.ClearMap, Rotation: rot.Rotation, Mode: mode, Practice: practice, Week: catalog.WorldBossWeek(now), Day: catalog.WorldBossDaily(now), Start: now, Ready: now.Add(time.Duration(rules.StartSeconds) * time.Second)}
	r.Deadline = r.Ready.Add(time.Duration(rules.Duration) * time.Second)
	seen := map[int64]bool{}
	connections := map[string]bool{}
	for _, m := range members {
		if seen[m.Role] || connections[m.Connection] || m.Connection == "" || m.Fame < uint32(rules.Fame) {
			return WorldBossRun{}, fmt.Errorf("invalid world boss roster")
		}
		seen[m.Role] = true
		connections[m.Connection] = true
		var p WorldBossMember
		var options []byte
		var level int
		if err = tx.QueryRowContext(ctx, `SELECT account,profession,options,level FROM characters WHERE id=?`, m.Role).Scan(&p.Account, &p.Job, &options, &level); err != nil {
			return WorldBossRun{}, err
		}
		if level < rules.Level || p.Account == "" {
			return WorldBossRun{}, fmt.Errorf("world boss member below level")
		}
		p.Role = m.Role
		p.Connection = m.Connection
		p.Growth = CreationGrowth(options)
		r.Members = append(r.Members, p)
	}
	b, err := json.Marshal(r)
	if err != nil {
		return WorldBossRun{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO worldboss_runs567(id,payload) VALUES(?,?)`, id, string(b)); err != nil {
		return WorldBossRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return WorldBossRun{}, err
	}
	return r, nil
}
func (r WorldBossRun) owns(role int64, conn string) bool {
	for _, m := range r.Members {
		if m.Role == role && m.Connection == conn {
			return true
		}
	}
	return false
}

// Record only a genuine server-observed successful C41. Ordinal is the
// authoritative scene coin count, not a client value. Replay can't double-penalize.
func (s *Store) ObserveWorldBossRevival(ctx context.Context, rules *catalog.WorldBossRule, id string, role int64, conn string, dungeon, mapID, used uint32, now time.Time) (WorldBossRun, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return WorldBossRun{}, e
	}
	defer tx.Rollback()
	r, e := worldBossRun(ctx, tx, id)
	if e != nil {
		return r, e
	}
	if rules == nil || rules.CoinPenaltySeconds != 20 || !r.owns(role, conn) || r.Dungeon != dungeon || r.ClearMap != mapID || r.Verified || now.Before(r.Ready) || now.After(r.Deadline) || used == 0 || used > 64 {
		return r, fmt.Errorf("invalid world boss revive context")
	}
	if used == r.CoinsUsed {
		return r, nil
	}
	if used != r.CoinsUsed+1 {
		return r, fmt.Errorf("invalid world boss revive ordinal")
	}
	r.CoinsUsed = used
	if !r.Practice {
		r.Deadline = r.Deadline.Add(-time.Duration(rules.CoinPenaltySeconds) * time.Second)
		if r.Deadline.Before(now) {
			r.Deadline = now
		}
	}
	if e = putWorldBossRun(ctx, tx, r); e != nil {
		return r, e
	}
	return r, tx.Commit()
}
func (s *Store) ObserveWorldBossDamage(ctx context.Context, id string, role int64, conn string, dungeon, mapID uint32, current, total uint64, now time.Time) (WorldBossRun, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return WorldBossRun{}, err
	}
	defer tx.Rollback()
	r, err := worldBossRun(ctx, tx, id)
	if err != nil {
		return r, err
	}
	if !r.owns(role, conn) || dungeon != r.Dungeon || mapID != r.ClearMap || r.Verified || now.Before(r.Ready) || now.After(r.Deadline) {
		return r, fmt.Errorf("invalid world boss damage context")
	}
	r.Damage = max(r.Damage, min(max(current, total), uint64(math.MaxInt64)))
	if err = putWorldBossRun(ctx, tx, r); err != nil {
		return r, err
	}
	return r, tx.Commit()
}
func (s *Store) CompleteWorldBoss(ctx context.Context, rules *catalog.WorldBossRule, id string, role int64, conn string, mapID uint32, score uint64, now time.Time) (WorldBossRun, error) {
	return s.completeWorldBoss(ctx, rules, id, role, conn, mapID, score, now, false)
}

// EndWorldBossContribution is a server-side terminal event, not a fabricated
// score packet. The caller verifies actual loaded boss room and terminal state.
// Freeze only damage observed before leaving, never client score.
func (s *Store) EndWorldBossContribution(ctx context.Context, rules *catalog.WorldBossRule, id string, role int64, conn string, mapID uint32, now time.Time) (WorldBossRun, error) {
	return s.completeWorldBoss(ctx, rules, id, role, conn, mapID, 0, now, true)
}
func (s *Store) completeWorldBoss(ctx context.Context, rules *catalog.WorldBossRule, id string, role int64, conn string, mapID uint32, score uint64, now time.Time, contributionOnly bool) (WorldBossRun, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return WorldBossRun{}, err
	}
	defer tx.Rollback()
	r, err := worldBossRun(ctx, tx, id)
	if err != nil {
		return r, err
	}
	if rules == nil || !r.owns(role, conn) || mapID != r.ClearMap {
		return r, fmt.Errorf("world boss settlement owner/map")
	}
	if r.Verified {
		return r, nil
	}
	// A score packet is only endpoint confirmation. It never determines damage.
	if !now.Before(r.Deadline) {
		now = r.Deadline
	} else if (!contributionOnly && score == 0) || now.Before(r.Ready.Add(time.Second)) {
		return r, fmt.Errorf("invalid world boss endpoint")
	}
	if r.Damage == 0 {
		return r, fmt.Errorf("no observed world boss damage")
	}
	r.Completed = now
	r.Verified = true
	r.ContributionOnly = contributionOnly
	if err = putWorldBossRun(ctx, tx, r); err != nil {
		return r, err
	}
	if !r.Practice {
		rewards := rules.ContributionRewards(r.Mode, r.Damage)
		if len(rewards) > 0 {
			for _, m := range r.Members {
				if err = queueWorldBossWeeklyContribution(ctx, tx, rules, m, r.Week, rewards, now); err != nil {
					return r, err
				}
			}
		}
	}
	return r, tx.Commit()
}

// Current native contribution tiers contain the full weekly quantities.
// Aggregate each newly reached tier once per account/week, including a legacy
// daily receipt if it already credited this week's material. Existing reward
// and mail rows are never modified or duplicated.
func queueWorldBossWeeklyContribution(ctx context.Context, tx *sql.Tx, rules *catalog.WorldBossRule, m WorldBossMember, week string, rewards []catalog.WorldBossReward, now time.Time) error {
	if len(rewards) == 0 {
		return nil
	}
	start, e := time.Parse("2006-01-02", week)
	if e != nil {
		return e
	}
	end := start.AddDate(0, 0, 7).Format("2006-01-02")
	item := rewards[0].Item
	var total uint64
	for _, r := range rewards {
		if r.Item != item {
			return fmt.Errorf("mixed contribution items")
		}
		total += uint64(r.Count)
	}
	if total > math.MaxUint32 {
		return fmt.Errorf("contribution overflow")
	}
	prefix := "weekly-contribution:" + week + ":" + m.Account + ":"
	rows, e := tx.QueryContext(ctx, `SELECT key,assets FROM worldboss_rewards567 WHERE account=? AND (substr(key,1,?)=? OR substr(key,1,6)='daily:')`, m.Account, len(prefix), prefix)
	if e != nil {
		return e
	}
	var paid uint64
	for rows.Next() {
		var key, raw string
		if e = rows.Scan(&key, &raw); e != nil {
			rows.Close()
			return e
		}
		if !strings.HasPrefix(key, prefix) {
			if len(key) < 16 || key[6:16] < week || key[6:16] >= end {
				continue
			}
		}
		var assets MailAssets
		if e = json.Unmarshal([]byte(raw), &assets); e != nil {
			rows.Close()
			return e
		}
		for _, v := range assets.Items {
			if v.Template == item {
				paid += uint64(v.Count)
			}
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if paid >= total {
		return nil
	}
	return queueWorldBossRewards(ctx, tx, rules, m, fmt.Sprintf("%s%d", prefix, total), []catalog.WorldBossReward{{Item: item, Count: uint32(total - paid)}}, now)
}
func queueWorldBossRewards(ctx context.Context, tx *sql.Tx, rules *catalog.WorldBossRule, m WorldBossMember, key string, rewards []catalog.WorldBossReward, now time.Time) error {
	var assets MailAssets
	for _, r := range rewards {
		def, ok := rules.Items[r.Item]
		if !ok || r.Count == 0 {
			return fmt.Errorf("unverified world boss reward %d", r.Item)
		}
		// CN N97/claim accepts one attachment; current daily tiers share
		// the same material and must aggregate into one visible mail.
		if len(assets.Items) == 0 {
			assets.Items = append(assets.Items, MailAttachment{Template: r.Item, Kind: def.Kind, Count: r.Count, StackLimit: def.StackLimit})
		} else {
			a := &assets.Items[0]
			if a.Template != r.Item || uint64(a.Count)+uint64(r.Count) > math.MaxUint32 {
				return fmt.Errorf("unsupported multi-item world boss reward")
			}
			a.Count += r.Count
		}
	}
	if len(assets.Items) == 0 {
		return nil
	}
	if !(CNMail{Attachment: assets.Items[0]}).Supported() {
		return fmt.Errorf("unsupported world boss mail attachment")
	}
	b, err := json.Marshal(assets)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO worldboss_rewards567(key,account,role,created,assets) VALUES(?,?,?,?,?)`, key, m.Account, m.Role, now.Unix(), string(b))
	return err
}
func validWorldBossRun(r WorldBossRun, rules *catalog.WorldBossRule, existing map[int64]string) bool {
	rot, mode, practice, ok := rules.Dungeon(r.Dungeon)
	if !ok || practice || r.Practice || !r.Verified || r.Damage == 0 || r.Completed.Before(r.Ready.Add(time.Second)) || r.Completed.After(r.Deadline) || rot.Rotation != r.Rotation || mode != r.Mode || rot.ClearMap != r.ClearMap || r.Week != catalog.WorldBossWeek(r.Start) || len(r.Members) == 0 || mode == 0 && len(r.Members) != 1 {
		return false
	}
	for _, m := range r.Members {
		if existing[m.Role] != m.Account || m.Account == "" {
			return false
		}
	}
	return true
}
func worldBossSum(a, b uint64) uint64 {
	if a >= math.MaxInt64 || b >= math.MaxInt64 || a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}
func worldBossLess(a, b WorldBossRun) bool {
	if a.Damage != b.Damage {
		return a.Damage > b.Damage
	}
	if !a.Completed.Equal(b.Completed) {
		return a.Completed.Before(b.Completed)
	}
	return a.ID < b.ID
}
func WorldBossRankings(rules *catalog.WorldBossRule, rows []WorldBossRun, existing map[int64]string, week string, rotation, mode int) []WorldBossRank {
	groups := map[string][]WorldBossRun{}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ID] || r.Week != week || r.Rotation != rotation || r.Mode != mode || !validWorldBossRun(r, rules, existing) {
			continue
		}
		seen[r.ID] = true
		key := r.Members[0].Account
		if mode == 1 {
			parts := []string{}
			for _, m := range r.Members {
				parts = append(parts, fmt.Sprintf("%s:%d", m.Account, m.Role))
			}
			sort.Strings(parts)
			key = strings.Join(parts, ",")
		}
		groups[key] = append(groups[key], r)
	}
	partitions := map[string][]WorldBossRank{}
	for _, g := range groups {
		sort.Slice(g, func(i, j int) bool {
			if !g[i].Completed.Equal(g[j].Completed) {
				return g[i].Completed.After(g[j].Completed)
			}
			return g[i].ID > g[j].ID
		})
		key := "team"
		n := len(g)
		if mode == 0 {
			cur := g[0].Members[0]
			key = fmt.Sprintf("%d:%d", cur.Job, cur.Growth)
			for i, x := range g {
				m := x.Members[0]
				if m.Role != cur.Role || m.Job != cur.Job || m.Growth != cur.Growth {
					n = i
					break
				}
			}
		}
		g = g[:n]
		sort.Slice(g, func(i, j int) bool { return worldBossLess(g[i], g[j]) })
		v := WorldBossRank{Best: g[0]}
		for _, r := range g {
			v.TotalDamage = worldBossSum(v.TotalDamage, r.Damage)
		}
		partitions[key] = append(partitions[key], v)
	}
	keys := []string{}
	for k := range partitions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []WorldBossRank
	for _, k := range keys {
		p := partitions[k]
		sort.Slice(p, func(i, j int) bool { return worldBossLess(p[i].Best, p[j].Best) })
		for i := range p {
			p[i].Rank = i + 1
			p[i].Population = len(p)
		}
		out = append(out, p...)
	}
	return out
}
func WorldBossGauge(rules *catalog.WorldBossRule, rows []WorldBossRun, existing map[int64]string, week string, rotation, mode int) uint64 {
	var total uint64
	seen := map[string]bool{}
	for _, r := range rows {
		if !seen[r.ID] && r.Week == week && r.Rotation == rotation && r.Mode == mode && validWorldBossRun(r, rules, existing) {
			seen[r.ID] = true
			total = worldBossSum(total, r.Damage)
		}
	}
	return total
}
func worldBossHistory(ctx context.Context, tx *sql.Tx) ([]WorldBossRun, map[int64]string, error) {
	roles := map[int64]string{}
	rr, err := tx.QueryContext(ctx, `SELECT id,account FROM characters`)
	if err != nil {
		return nil, nil, err
	}
	for rr.Next() {
		var id int64
		var acc string
		if err = rr.Scan(&id, &acc); err != nil {
			rr.Close()
			return nil, nil, err
		}
		roles[id] = acc
	}
	err = rr.Err()
	rr.Close()
	if err != nil {
		return nil, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT payload FROM worldboss_runs567 WHERE verified=1`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []WorldBossRun
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			return nil, nil, err
		}
		var r WorldBossRun
		if json.Unmarshal([]byte(raw), &r) == nil {
			out = append(out, r)
		}
	}
	return out, roles, rows.Err()
}
func (s *Store) WorldBossRankings(ctx context.Context, rules *catalog.WorldBossRule, week string, rotation, mode int) ([]WorldBossRank, error) {
	if err := s.OpenWorldBoss(ctx); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, roles, err := worldBossHistory(ctx, tx)
	if err != nil {
		return nil, err
	}
	return WorldBossRankings(rules, rows, roles, week, rotation, mode), nil
}

// Queue and deliver only genuine prizes for actual historical participation.
// Account/week/mode dedupe matches the 12/29 source. Queue survives bag/mail
// interruptions; a full mailbox never consumes or loses the reward.
func (s *Store) DeliverWorldBossMail(ctx context.Context, rules *catalog.WorldBossRule, account string, now time.Time) (int, error) {
	if account == "" || now.IsZero() {
		return 0, fmt.Errorf("invalid world boss recipient")
	}
	if err := s.OpenWorldBoss(ctx); err != nil {
		return 0, err
	}
	if err := s.OpenMail(ctx); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, roles, err := worldBossHistory(ctx, tx)
	if err != nil {
		return 0, err
	}
	type cycle struct {
		week     string
		rotation int
	}
	cycles := map[cycle][]WorldBossRun{}
	for _, r := range rows {
		if validWorldBossRun(r, rules, roles) {
			k := cycle{r.Week, r.Rotation}
			cycles[k] = append(cycles[k], r)
		}
	}
	keys := []cycle{}
	for k := range cycles {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].week != keys[j].week {
			return keys[i].week < keys[j].week
		}
		return keys[i].rotation < keys[j].rotation
	})
	member := func(r WorldBossRun) (WorldBossMember, bool) {
		for _, m := range r.Members {
			if m.Account == account {
				return m, true
			}
		}
		return WorldBossMember{}, false
	}
	for _, k := range keys {
		award, e := catalog.WorldBossAwardAt(k.week)
		if e != nil || now.After(award.AddDate(0, 0, 30)) {
			continue
		}
		// A terminal contribution-only record is displayed in the actual score
		// history but must not manufacture a boss kill or ranked prize.
		group := []WorldBossRun{}
		for _, r := range cycles[k] {
			if !r.ContributionOnly {
				group = append(group, r)
			}
		}
		sort.Slice(group, func(i, j int) bool {
			if !group[i].Completed.Equal(group[j].Completed) {
				return group[i].Completed.Before(group[j].Completed)
			}
			return group[i].ID < group[j].ID
		})
		for _, r := range group {
			if m, ok := member(r); ok && WorldBossGauge(rules, group, roles, k.week, k.rotation, r.Mode) >= rules.BossHP {
				if err = queueWorldBossRewards(ctx, tx, rules, m, "kill:"+k.week+":"+account, []catalog.WorldBossReward{rules.Kill}, now); err != nil {
					return 0, err
				}
				break
			}
		}
		if now.Before(award) {
			continue
		}
		for mode := 0; mode < 2; mode++ {
			ranked := WorldBossRankings(rules, group, roles, k.week, k.rotation, mode)
			sort.Slice(ranked, func(i, j int) bool {
				if ranked[i].Rank != ranked[j].Rank {
					return ranked[i].Rank < ranked[j].Rank
				}
				return worldBossLess(ranked[i].Best, ranked[j].Best)
			})
			for _, r := range ranked {
				if m, ok := member(r.Best); ok {
					if reward, ok := rules.RankReward(k.rotation, mode, r.Rank, r.Population); ok {
						if err = queueWorldBossRewards(ctx, tx, rules, m, fmt.Sprintf("rank:%s:%d:%s", k.week, mode, account), []catalog.WorldBossReward{reward}, now); err != nil {
							return 0, err
						}
					}
					break
				}
			}
		}
	}
	q, err := tx.QueryContext(ctx, `SELECT key,role,created,assets FROM worldboss_rewards567 WHERE account=? AND delivered=0 ORDER BY key`, account)
	if err != nil {
		return 0, err
	}
	type pending struct {
		key, assets   string
		role, created int64
	}
	var todo []pending
	for q.Next() {
		var p pending
		if err = q.Scan(&p.key, &p.role, &p.created, &p.assets); err != nil {
			q.Close()
			return 0, err
		}
		todo = append(todo, p)
	}
	err = q.Err()
	q.Close()
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, p := range todo {
		if roles[p.role] != account {
			continue
		}
		available, err := pendingCNMail(ctx, tx, p.role, true)
		if err != nil {
			return 0, err
		}
		if len(available) >= CNMailLimit {
			continue
		}
		var id int64
		if err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'世界领主奖励','世界领主参与奖励',?,1,?) RETURNING id`, p.role, p.created, "worldboss:"+p.key).Scan(&id); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)`, id, p.assets); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE worldboss_rewards567 SET delivered=1 WHERE key=? AND delivered=0`, p.key); err != nil {
			return 0, err
		}
		sent++
	}
	return sent, tx.Commit()
}

type WorldBossView struct {
	Normal, Challenge                             uint64
	Rank, Population                              uint32
	Best, Total, Score                            uint64
	HasRecord, HasAward                           bool
	PendingRecord, PendingRankAward               bool
	NormalHealthResolved, ChallengeHealthResolved bool
}

func (s *Store) WorldBossView(ctx context.Context, rules *catalog.WorldBossRule, role int64, week string, rotation, mode int) (WorldBossView, error) {
	var out WorldBossView
	if err := s.OpenWorldBoss(ctx); err != nil {
		return out, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	rows, roles, err := worldBossHistory(ctx, tx)
	if err != nil {
		return out, err
	}
	account := roles[role]
	if account == "" {
		return out, fmt.Errorf("missing world boss account")
	}
	out.Normal = WorldBossGauge(rules, rows, roles, week, rotation, 0)
	out.Challenge = WorldBossGauge(rules, rows, roles, week, rotation, 1)
	// The native health button is enabled by a depleted global gauge unless
	// its separate per-mode resolved flag is set. A contribution-only run
	// counts in the displayed gauge, but is not an eligible kill receipt.
	var killDelivered int
	e := tx.QueryRowContext(ctx, `SELECT delivered FROM worldboss_rewards567 WHERE key=?`, "kill:"+week+":"+account).Scan(&killDelivered)
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	eligibleRuns := []WorldBossRun{}
	owned := [2]bool{}
	for _, run := range rows {
		if run.Week != week || run.Rotation != rotation || run.ContributionOnly || !validWorldBossRun(run, rules, roles) {
			continue
		}
		eligibleRuns = append(eligibleRuns, run)
		for _, m := range run.Members {
			if m.Account == account && run.Mode >= 0 && run.Mode < 2 {
				owned[run.Mode] = true
			}
		}
	}
	resolved := func(m int, gauge uint64) bool {
		if gauge < rules.BossHP {
			return false
		}
		eligible := owned[m] && WorldBossGauge(rules, eligibleRuns, roles, week, rotation, m) >= rules.BossHP
		return !eligible || killDelivered == 1
	}
	out.NormalHealthResolved = resolved(0, out.Normal)
	out.ChallengeHealthResolved = resolved(1, out.Challenge)
	// N2768 flags are a pending modal latch, not historical possession.
	// The actual record is retained even when normal mail is already sent.
	var pending int
	weekStart, e := time.Parse("2006-01-02", week)
	if e != nil {
		return out, e
	}
	weekEnd := weekStart.AddDate(0, 0, 7).Format("2006-01-02")
	prefix := "weekly-contribution:" + week + ":" + account + ":"
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM worldboss_rewards567 WHERE account=? AND delivered=0 AND (substr(key,1,?)=? OR (substr(key,1,6)='daily:' AND substr(key,7,10)>=? AND substr(key,7,10)<?))`, account, len(prefix), prefix, week, weekEnd).Scan(&pending); err != nil {
		return out, err
	}
	out.PendingRecord = pending > 0

	ranked := WorldBossRankings(rules, rows, roles, week, rotation, mode)
	sort.Slice(ranked, func(i, j int) bool { return worldBossLess(ranked[i].Best, ranked[j].Best) })
	for _, r := range ranked {
		for _, m := range r.Best.Members {
			if m.Account == account {
				out.Rank = uint32(r.Rank)
				out.Population = uint32(r.Population)
				out.Best = r.Best.Damage
				out.Total = r.TotalDamage
				out.Score = rules.Score(mode, r.Best.Damage)
				out.HasRecord = true
				var delivered int
				e := tx.QueryRowContext(ctx, `SELECT delivered FROM worldboss_rewards567 WHERE key=?`, fmt.Sprintf("rank:%s:%d:%s", week, mode, account)).Scan(&delivered)
				if e == nil {
					out.HasAward = true
					out.PendingRankAward = delivered == 0
				} else if e != sql.ErrNoRows {
					return out, e
				}
				return out, nil
			}
		}
	}
	return out, nil
}
func (s *Store) DeliverWorldBossRoleMail(ctx context.Context, rules *catalog.WorldBossRule, role int64, now time.Time) (int, error) {
	var account string
	if err := s.db.QueryRowContext(ctx, `SELECT account FROM characters WHERE id=?`, role).Scan(&account); err != nil {
		return 0, err
	}
	return s.DeliverWorldBossMail(ctx, rules, account, now)
}
