package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"sort"
	"time"
)

type NightmareRecoveryUse struct {
	Run     string
	Attempt uint32
	Unknown bool
	Receipt string
}
type NightmareScoreRecord struct {
	Role                        int64
	Run, Period                 string
	Dungeon                     uint32
	Slot                        uint32
	Job, Growth                 byte
	Completed                   int64
	Kill, Time, Recovery, Death int32
}

func (r NightmareScoreRecord) KnownScore() int64 {
	return int64(r.Kill) + int64(r.Time) + int64(r.Recovery) + int64(r.Death)
}
func (s *Store) OpenNightmareScores(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS nightmare_attempt567(role INTEGER NOT NULL,run TEXT NOT NULL,attempt INTEGER NOT NULL,dungeon INTEGER NOT NULL,started INTEGER NOT NULL,recovery INTEGER NOT NULL DEFAULT 0,known INTEGER NOT NULL DEFAULT 1,PRIMARY KEY(role,run));
 CREATE TABLE IF NOT EXISTS nightmare_recovery_receipts567(role INTEGER NOT NULL,run TEXT NOT NULL,attempt INTEGER NOT NULL,receipt TEXT NOT NULL,PRIMARY KEY(role,run,attempt,receipt));
 CREATE TABLE IF NOT EXISTS nightmare_score567(role INTEGER NOT NULL,run TEXT NOT NULL,attempt INTEGER NOT NULL,period TEXT NOT NULL,dungeon INTEGER NOT NULL,slot INTEGER NOT NULL,job INTEGER NOT NULL,growth INTEGER NOT NULL,completed INTEGER NOT NULL,kill INTEGER NOT NULL,time INTEGER NOT NULL,recovery INTEGER NOT NULL,death INTEGER NOT NULL,PRIMARY KEY(role,run));`+nightmareMonthlySchema567)
	return err
}
func (s *Store) BeginNightmareAttempt(ctx context.Context, role int64, run string, dungeon uint32, now time.Time) (uint32, error) {
	if run == "" || now.IsZero() || dungeon != 100004530 && dungeon != 100004531 {
		return 0, fmt.Errorf("invalid nightmare attempt")
	}
	if err := s.OpenNightmareScores(ctx); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var paid int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM conquest_runs WHERE character_id=? AND run=? AND content=32 AND dungeon=? AND settled=0`, role, run, 100004530).Scan(&paid); err != nil || paid != 1 {
		return 0, fmt.Errorf("unpaid nightmare attempt")
	}
	var n uint32
	err = tx.QueryRowContext(ctx, `INSERT INTO nightmare_attempt567(role,run,attempt,dungeon,started) VALUES(?,?,1,?,?) ON CONFLICT(role,run) DO UPDATE SET attempt=attempt+1,started=excluded.started,recovery=0,known=1 WHERE dungeon=excluded.dungeon RETURNING attempt`, role, run, dungeon, now.UnixMilli()).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
func recordNightmareRecovery(ctx context.Context, tx *sql.Tx, role int64, use []NightmareRecoveryUse) error {
	if len(use) == 0 {
		return nil
	}
	if len(use) != 1 || use[0].Run == "" || use[0].Attempt == 0 {
		return fmt.Errorf("invalid nightmare recovery checkpoint")
	}
	v := use[0]
	if v.Receipt != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO nightmare_recovery_receipts567 VALUES(?,?,?,?)`, role, v.Run, v.Attempt, v.Receipt); err != nil {
			return err
		}
	}
	delta := 1
	known := 1
	if v.Unknown {
		delta = 0
		known = 0
	}
	r, err := tx.ExecContext(ctx, `UPDATE nightmare_attempt567 SET recovery=recovery+?,known=known*? WHERE role=? AND run=? AND attempt=? AND recovery+?<=8 AND EXISTS(SELECT 1 FROM conquest_runs WHERE character_id=? AND run=? AND content=32 AND settled=0)`, delta, known, role, v.Run, v.Attempt, delta, role, v.Run)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil || n != 1 {
		return fmt.Errorf("nightmare recovery exhausted or stale attempt")
	}
	return nil
}
func (s *Store) NightmareRecoveryCount(ctx context.Context, role int64, use NightmareRecoveryUse) (int32, error) {
	var n int32
	err := s.db.QueryRowContext(ctx, `SELECT recovery FROM nightmare_attempt567 WHERE role=? AND run=? AND attempt=?`, role, use.Run, use.Attempt).Scan(&n)
	return n, err
}
func (s *Store) SettleNightmareKnown(ctx context.Context, role int64, use NightmareRecoveryUse, rule catalog.Conquest, sceneDungeon uint32, slot uint32, elapsedMS int64, deathPenalty int32, now time.Time) (NightmareScoreRecord, error) {
	var out NightmareScoreRecord
	if rule.Content != 32 || use.Attempt == 0 || use.Run == "" || elapsedMS <= 0 || elapsedMS > 3600000 || deathPenalty > 0 || rule.ActionPointDiePenalty >= 0 || deathPenalty%rule.ActionPointDiePenalty != 0 || int(slot) >= len(rule.Stages) || rule.Stages[slot].DungeonID != sceneDungeon {
		return out, fmt.Errorf("invalid nightmare clear telemetry")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var recovery int32
	var known bool
	var start int64
	var period string
	err = tx.QueryRowContext(ctx, `SELECT a.recovery,a.known,a.started,r.period,c.profession,c.options FROM nightmare_attempt567 a JOIN conquest_runs r ON r.character_id=a.role AND r.run=a.run JOIN characters c ON c.id=a.role WHERE a.role=? AND a.run=? AND a.attempt=? AND a.dungeon=? AND r.content=32 AND r.settled=0`, role, use.Run, use.Attempt, sceneDungeon).Scan(&recovery, &known, &start, &period, &out.Job, new([]byte))
	// Read growth from the persisted creation options, not client input.
	if err == sql.ErrNoRows {
		err = tx.QueryRowContext(ctx, `SELECT role,run,period,dungeon,slot,job,growth,completed,kill,time,recovery,death FROM nightmare_score567 WHERE role=? AND run=?`, role, use.Run).Scan(&out.Role, &out.Run, &out.Period, &out.Dungeon, &out.Slot, &out.Job, &out.Growth, &out.Completed, &out.Kill, &out.Time, &out.Recovery, &out.Death)
		return out, err
	}
	if err != nil {
		return out, err
	}
	if now.UnixMilli() < start || elapsedMS > now.UnixMilli()-start+1000 || recovery < 0 || recovery > 8 {
		return out, fmt.Errorf("invalid nightmare attempt elapsed/counters")
	}
	var options []byte
	if err = tx.QueryRowContext(ctx, `SELECT options FROM characters WHERE id=?`, role).Scan(&options); err != nil {
		return out, err
	}
	out.Role, out.Run, out.Period, out.Dungeon, out.Slot = role, use.Run, period, sceneDungeon, slot
	out.Growth = CreationGrowth(options)
	out.Completed = now.UnixMilli()
	out.Kill = rule.ActionPointKillMonster
	out.Time = catalog.NightmareTimePenalty(elapsedMS, rule.ActionPointTimePenalty)
	out.Recovery = recovery * rule.ActionPointPotionPenalty
	out.Death = deathPenalty
	if _, err = tx.ExecContext(ctx, `UPDATE conquest_runs SET settled=1 WHERE character_id=? AND run=? AND settled=0`, role, use.Run); err != nil {
		return out, err
	}
	if known {
		_, err = tx.ExecContext(ctx, `INSERT INTO nightmare_score567 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, out.Role, out.Run, use.Attempt, out.Period, out.Dungeon, out.Slot, out.Job, out.Growth, out.Completed, out.Kill, out.Time, out.Recovery, out.Death)
		if err != nil {
			return out, err
		}
	}
	return out, tx.Commit()
}
func (s *Store) NightmareKnownScores(ctx context.Context, period string, dungeon uint32) ([]NightmareScoreRecord, error) {
	if err := s.OpenNightmareScores(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.role,r.run,r.period,r.dungeon,r.slot,r.job,r.growth,r.completed,r.kill,r.time,r.recovery,r.death FROM nightmare_score567 r JOIN characters c ON c.id=r.role WHERE r.period=? AND r.dungeon=? AND NOT EXISTS(SELECT 1 FROM nightmare_rank_excluded567 x WHERE x.role=r.role AND x.run=r.run AND x.attempt=r.attempt)`, period, dungeon)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	best := map[int64]NightmareScoreRecord{}
	less := func(a, b NightmareScoreRecord) bool {
		if a.KnownScore() != b.KnownScore() {
			return a.KnownScore() > b.KnownScore()
		}
		if a.Completed != b.Completed {
			return a.Completed < b.Completed
		}
		return a.Run < b.Run
	}
	for rows.Next() {
		var r NightmareScoreRecord
		if err = rows.Scan(&r.Role, &r.Run, &r.Period, &r.Dungeon, &r.Slot, &r.Job, &r.Growth, &r.Completed, &r.Kill, &r.Time, &r.Recovery, &r.Death); err != nil {
			return nil, err
		}
		if v, ok := best[r.Role]; !ok || less(r, v) {
			best[r.Role] = r
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	out := []NightmareScoreRecord{}
	for _, r := range best {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Job != b.Job {
			return a.Job < b.Job
		}
		if a.Growth != b.Growth {
			return a.Growth < b.Growth
		}
		return less(a, b)
	})
	return out, nil
}
