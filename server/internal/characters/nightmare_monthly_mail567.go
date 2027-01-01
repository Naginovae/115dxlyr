package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// The qualifying evidence table must be written by an authoritative full
// battle telemetry implementation. The existing known-score path deliberately
// never writes it: it has no measured hit penalty or authoritative phase/HP
// proof. Excluding unverified competitors would inflate others' ranks, so a
// group containing any unverified score remains blocked until reviewed.
const nightmareMonthlySchema567 = `CREATE TABLE IF NOT EXISTS nightmare_rank_evidence567(role INTEGER NOT NULL,run TEXT NOT NULL,attempt INTEGER NOT NULL,hit INTEGER NOT NULL,phase_verified INTEGER NOT NULL CHECK(phase_verified=1),hp_verified INTEGER NOT NULL CHECK(hp_verified=1),PRIMARY KEY(role,run,attempt));
CREATE TABLE IF NOT EXISTS nightmare_rank_excluded567(role INTEGER NOT NULL,run TEXT NOT NULL,attempt INTEGER NOT NULL,reason TEXT NOT NULL,PRIMARY KEY(role,run,attempt));
CREATE TABLE IF NOT EXISTS nightmare_rank_mail567(role INTEGER NOT NULL,period TEXT NOT NULL,run TEXT NOT NULL,rank INTEGER NOT NULL,population INTEGER NOT NULL,mail_count INTEGER NOT NULL,created INTEGER NOT NULL,PRIMARY KEY(role,period));`

type nightmareMonthlyCandidate567 struct {
	NightmareScoreRecord
	Attempt             uint32
	Hit                 int32
	Confirmed, Excluded bool
}
type NightmareMonthlyResult567 struct {
	Blocked                     bool
	Rank, Population, Delivered int
	Period                      string
}

func nightmareAwardItems567(r catalog.NightmareMonthlyRules567, dungeon uint32, rank, pop int) ([]catalog.NightmareRewardItem567, error) {
	if rank < 1 || pop < 1 || rank > pop {
		return nil, fmt.Errorf("invalid Nightmare rank")
	}
	rows := r.Rate
	if pop < 100 {
		rows = r.Minimum
	}
	var out []catalog.NightmareRewardItem567
	for _, v := range rows {
		qualifies := rank <= int(v.Cutoff)
		if pop >= 100 {
			qualifies = rank*100 <= pop*int(v.Cutoff)
		}
		if qualifies {
			out = append(out, v.Reward)
			break
		}
	}
	if len(out) != 1 {
		return nil, fmt.Errorf("Nightmare reward ladder does not cover rank")
	}
	b, ok := r.Best[dungeon]
	if !ok || len(b.Cutoffs) != 2 || len(b.Rewards) == 0 {
		return nil, fmt.Errorf("missing Nightmare best ladder")
	}
	// [best] is inclusive first/last rank; official historical documentation
	// awards both authored items to the top ten per advancement.
	if rank >= int(b.Cutoffs[0]) && rank <= int(b.Cutoffs[1]) {
		out = append(out, b.Rewards...)
	}
	return out, nil
}

// Rank only completed current-source rows from the just-closed month's
// authoritative profession/growth cohort. Ties go to the earlier clear, and
// an unresolved exact simultaneous tie blocks payout rather than inventing
// an official tie-breaker.
func nightmareMonthlyRank567(rows []nightmareMonthlyCandidate567, role int64) (winner nightmareMonthlyCandidate567, rank, pop int, blocked bool) {
	var job, growth byte
	present := false
	for _, r := range rows {
		if r.Role == role && !r.Excluded {
			job, growth = r.Job, r.Growth
			present = true
			break
		}
	}
	if !present {
		return
	}
	best := map[int64]nightmareMonthlyCandidate567{}
	score := func(r nightmareMonthlyCandidate567) int64 { return r.KnownScore() + int64(r.Hit) }
	less := func(a, b nightmareMonthlyCandidate567) bool {
		if score(a) != score(b) {
			return score(a) > score(b)
		}
		return a.Completed < b.Completed
	}
	for _, r := range rows {
		if r.Excluded || r.Job != job || r.Growth != growth {
			continue
		}
		if !r.Confirmed || r.Hit > 0 || r.Hit%40 != 0 {
			return winner, 0, 0, true
		}
		if prior, ok := best[r.Role]; !ok || less(r, prior) {
			best[r.Role] = r
		}
	}
	list := make([]nightmareMonthlyCandidate567, 0, len(best))
	for _, r := range best {
		list = append(list, r)
	}
	sort.Slice(list, func(i, j int) bool { return less(list[i], list[j]) })
	for i, r := range list {
		if i > 0 && score(r) == score(list[i-1]) && r.Completed == list[i-1].Completed {
			return winner, 0, 0, true
		}
		if r.Role == role {
			winner, rank = r, i+1
		}
	}
	return winner, rank, len(list), false
}

// Deliver only on a verified Seria-room login, during the immediately
// following monthly window. Each character/period is atomic and idempotent;
// a full mailbox defers rather than losing the award. Caller supplies real
// current-source stackable metadata for every reward template.
func (s *Store) DeliverNightmareMonthlyRoleMail567(ctx context.Context, rule catalog.Conquest, rules catalog.NightmareMonthlyRules567, role int64, now time.Time, inSeria bool, resolve func(uint32) (MailAttachment, error)) (NightmareMonthlyResult567, error) {
	var out NightmareMonthlyResult567
	if role <= 0 || now.IsZero() || rule.Content != 32 || resolve == nil {
		return out, fmt.Errorf("invalid Nightmare monthly delivery")
	}
	if !inSeria {
		return out, nil
	}
	if err := s.OpenNightmareScores(ctx); err != nil {
		return out, err
	}
	if err := s.OpenMail(ctx); err != nil {
		return out, err
	}
	if _, err := s.db.ExecContext(ctx, nightmareMonthlySchema567); err != nil {
		return out, err
	}
	cn := time.FixedZone("CN", 8*3600)
	n := now.In(cn).Add(-6 * time.Hour)
	closed := time.Date(n.Year(), n.Month(), 1, 6, 0, 0, 0, cn)
	start := closed.AddDate(0, -1, 0)
	out.Period = start.Add(time.Second).Format("M:2006-01")
	slot := rule.RotationIndex(start)
	route := rule.RouteAt(slot)
	if len(route) != 1 {
		return out, fmt.Errorf("invalid Nightmare closed slot")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	var receipt int
	e = tx.QueryRowContext(ctx, `SELECT count(*) FROM nightmare_rank_mail567 WHERE role=? AND period=?`, role, out.Period).Scan(&receipt)
	if e != nil {
		return out, e
	}
	if receipt != 0 {
		return out, tx.Commit()
	}
	// A settled clear whose telemetry was unknown may have no score row.
	// Excluding it while ranking others could change the true population.
	var incomplete int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM conquest_runs r WHERE r.content=32 AND r.settled=1 AND r.period=? AND NOT EXISTS(SELECT 1 FROM nightmare_score567 s WHERE s.role=r.character_id AND s.run=r.run)`, out.Period).Scan(&incomplete); e != nil {
		return out, e
	}
	if incomplete != 0 {
		out.Blocked = true
		return out, tx.Commit()
	}
	q, e := tx.QueryContext(ctx, `SELECT s.role,s.run,s.attempt,s.period,s.dungeon,s.slot,s.job,s.growth,s.completed,s.kill,s.time,s.recovery,s.death,coalesce(v.hit,0),v.run IS NOT NULL,x.run IS NOT NULL FROM nightmare_score567 s JOIN characters c ON c.id=s.role JOIN conquest_runs r ON r.character_id=s.role AND r.run=s.run AND r.content=32 AND r.settled=1 LEFT JOIN nightmare_rank_evidence567 v ON v.role=s.role AND v.run=s.run AND v.attempt=s.attempt LEFT JOIN nightmare_rank_excluded567 x ON x.role=s.role AND x.run=s.run AND x.attempt=s.attempt WHERE s.period=?`, out.Period)
	if e != nil {
		return out, e
	}
	var rows []nightmareMonthlyCandidate567
	for q.Next() {
		var a nightmareMonthlyCandidate567
		if e = q.Scan(&a.Role, &a.Run, &a.Attempt, &a.Period, &a.Dungeon, &a.Slot, &a.Job, &a.Growth, &a.Completed, &a.Kill, &a.Time, &a.Recovery, &a.Death, &a.Hit, &a.Confirmed, &a.Excluded); e != nil {
			q.Close()
			return out, e
		}
		if a.Dungeon != route[0].DungeonID || a.Slot != uint32(slot) || a.Completed < start.UnixMilli() || a.Completed >= closed.UnixMilli() || a.Kill != rule.ActionPointKillMonster || a.Time > 0 || a.Time < -360000 || a.Recovery > 0 || a.Recovery < -120000 || a.Recovery%15000 != 0 || a.Death > 0 || a.Death%50000 != 0 {
			a.Confirmed = false
		}
		rows = append(rows, a)
	}
	e = q.Err()
	q.Close()
	if e != nil {
		return out, e
	}
	winner, rank, pop, blocked := nightmareMonthlyRank567(rows, role)
	out.Blocked, out.Rank, out.Population = blocked, rank, pop
	if blocked || rank == 0 {
		return out, tx.Commit()
	}
	awards, e := nightmareAwardItems567(rules, winner.Dungeon, rank, pop)
	if e != nil {
		return out, e
	}
	var items []MailAttachment
	for _, a := range awards {
		item, e := resolve(a.Item)
		if e != nil || item.Template != a.Item || item.Equipment || item.Avatar {
			return out, fmt.Errorf("unverified Nightmare reward item %d: %v", a.Item, e)
		}
		item.Count = a.Count
		items = append(items, item)
	}
	items, e = conquestAttachments(items)
	if e != nil {
		return out, e
	}
	available, e := pendingCNMail(ctx, tx, role, true)
	if e != nil {
		return out, e
	}
	if len(available)+len(items) > CNMailLimit {
		return out, tx.Commit()
	}
	for j, item := range items {
		data, e := json.Marshal(MailAssets{Items: []MailAttachment{item}})
		if e != nil {
			return out, e
		}
		var id int64
		key := fmt.Sprintf("nightmare-rank:%s:%d:%d", out.Period, role, j)
		if e = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'噩梦循环挑战','上月噩梦循环挑战排名奖励',?,1,?) RETURNING id`, role, now.Unix(), key).Scan(&id); e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)`, id, string(data)); e != nil {
			return out, e
		}
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO nightmare_rank_mail567 VALUES(?,?,?,?,?,?,?)`, role, out.Period, winner.Run, rank, pop, len(items), now.Unix()); e != nil {
		return out, e
	}
	out.Delivered = len(items)
	return out, tx.Commit()
}

// Exact, reviewed anomaly exclusion without deleting or altering the original
// known score. Called only by an authorized migration/review step, never by
// a gameplay packet handler. A changed identity refuses the exclusion.
func (s *Store) ExcludeNightmareScore567(ctx context.Context, expected NightmareScoreRecord, attempt uint32, reason string) error {
	if expected.Role <= 0 || expected.Run == "" || attempt == 0 || reason == "" {
		return fmt.Errorf("invalid anomaly audit")
	}
	if err := s.OpenNightmareScores(ctx); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, nightmareMonthlySchema567); err != nil {
		return err
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var actual NightmareScoreRecord
	var actualAttempt uint32
	e = tx.QueryRowContext(ctx, `SELECT role,run,attempt,period,dungeon,slot,job,growth,completed,kill,time,recovery,death FROM nightmare_score567 WHERE role=? AND run=?`, expected.Role, expected.Run).Scan(&actual.Role, &actual.Run, &actualAttempt, &actual.Period, &actual.Dungeon, &actual.Slot, &actual.Job, &actual.Growth, &actual.Completed, &actual.Kill, &actual.Time, &actual.Recovery, &actual.Death)
	if e != nil || actual != expected || actualAttempt != attempt {
		return fmt.Errorf("anomaly identity changed: %v", e)
	}
	var existing string
	e = tx.QueryRowContext(ctx, `SELECT reason FROM nightmare_rank_excluded567 WHERE role=? AND run=? AND attempt=?`, expected.Role, expected.Run, attempt).Scan(&existing)
	if e == nil {
		if existing != reason {
			return fmt.Errorf("anomaly audit changed")
		}
		return tx.Commit()
	}
	if e != sql.ErrNoRows {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO nightmare_rank_excluded567 VALUES(?,?,?,?)`, expected.Role, expected.Run, attempt, reason); e != nil {
		return e
	}
	return tx.Commit()
}
