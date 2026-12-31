package characters

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

// 56.7.15 /1210_RomeoSpec/LightSpecEvent.evt reuses 2666. Its receipts
// must never collide with the earlier PvP weekly visit reward.
const romeo567Title = "罗米奥的同行冒险记录"

// chn_event_2666_romeo_spec_period, measured in CN game days.
var romeo567Start = time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC)

func romeo567Active(at time.Time) bool {
	return !at.Before(romeo567Start) && at.Before(romeo567Start.Add(28*24*time.Hour))
}

const romeo567Schema = `
CREATE TABLE IF NOT EXISTS romeo567_runs(
 role INTEGER NOT NULL, action TEXT NOT NULL, PRIMARY KEY(role,action));
CREATE TABLE IF NOT EXISTS romeo567_progress(
 account TEXT NOT NULL, week INTEGER NOT NULL, owner INTEGER NOT NULL,
 spec INTEGER NOT NULL, n INTEGER NOT NULL,
 PRIMARY KEY(account,week,owner,spec))`

var romeo567Goals = [...]int{50, 2, 1, 1, 4, 8, 12}
var romeo567Rewards = [...]MailAttachment{
	{Template: 490044465, Count: 1, Kind: "[booster]"},
	{Template: 490044467, Count: 15, Kind: "[waste]", StackLimit: 1000},
	{Template: 10421371, Count: 30, Kind: "[material]"},
	{Template: 10413522, Count: 5, Kind: "[material]"},
	{Template: 490044468, Count: 1, Kind: "[booster]"},
	{Template: 490044487, Count: 3, Kind: "[booster selection]"},
	{Template: 490044488, Count: 1, Kind: "[booster]"},
}

func romeo567Week(at time.Time) int64 {
	// Thursday 06:00 in China. The Unix epoch started on a Thursday.
	return (at.Unix() + 2*3600) / (7 * 86400)
}

func romeo567Mission(e MiracleNoteEvent) int {
	if len(e.Acquired) > 0 || e.Login || e.Chat != "" {
		return -1
	}
	switch {
	case e.PrimevalClear && e.Dungeon == catalog.PrimevalRoadDungeonID && !e.RaidClear && !e.LegionClear && !e.ConquestClear:
		return 0
	case e.ConquestClear && !e.RaidClear && !e.LegionClear:
		// The seven named higher dungeons, excluding the separate
		// Nightmare challenge (32). Only the final clear counts.
		switch e.Conquest {
		case 24, 25, 26, 31, 35, 36, 37:
			return 1
		}
	case e.LegionClear && !e.ConquestClear && (e.Legion == 106 || e.Legion == 107):
		// groupClear also sets RaidClear on legion completions.
		return 2
	case e.RaidClear && !e.LegionClear && !e.ConquestClear && (e.Raid == 14 || e.Raid == 15):
		return 3
	}
	return -1
}

// Use role zero for shared account counters. Spec 4 stores the weekly
// contribution to all three lifetime targets, never individual claim flags.
func advanceRomeo567(ctx context.Context, tx *sql.Tx, account string, week, owner int64, spec int) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, `INSERT INTO romeo567_progress(account,week,owner,spec,n)
 VALUES(?,?,?,?,1) ON CONFLICT(account,week,owner,spec) DO UPDATE SET n=n+1
 WHERE n<? RETURNING n`, account, week, owner, spec, romeo567Goals[spec]).Scan(&n)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return spec == 4 || n == romeo567Goals[spec], nil
}

// RecordRomeo567 accepts only confirmed completion transitions from the
// session. A run, its progress and all resulting mail commit together.
func (s *Store) RecordRomeo567(ctx context.Context, role int64, e MiracleNoteEvent) ([]uint32, error) {
	spec := romeo567Mission(e)
	if spec < 0 {
		return nil, nil
	}
	if role <= 0 || strings.TrimSpace(e.Key) == "" || e.At.Unix() <= 0 {
		return nil, fmt.Errorf("invalid Romeo completion")
	}
	if !romeo567Active(e.At) {
		return nil, nil
	}
	if _, err := s.db.ExecContext(ctx, romeo567Schema); err != nil {
		return nil, err
	}
	if err := s.OpenMail(ctx); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "INSERT INTO romeo567_runs(role,action) VALUES(?,?) ON CONFLICT DO NOTHING", role, e.Key)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}
	var account string
	var latest int64
	err = tx.QueryRowContext(ctx, `SELECT c.account, COALESCE((SELECT MAX(week) FROM romeo567_progress WHERE account=c.account),0)
 FROM characters c WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&account, &latest)
	if err != nil {
		return nil, err
	}
	week := romeo567Week(e.At)
	if week < latest {
		return nil, tx.Commit()
	}
	owner := role
	if spec == 0 {
		owner = 0
	}
	completed, err := advanceRomeo567(ctx, tx, account, week, owner, spec)
	if err != nil {
		return nil, err
	}
	if !completed {
		return nil, tx.Commit()
	}
	claim := attendanceClaim{key: fmt.Sprintf("romeo567:%d:%d:%d", week, owner, spec), title: romeo567Title,
		items: []attendanceItem{{asset: romeo567Rewards[spec]}}}
	// A fifth task still gets its own reward, but does not contribute
	// toward the 4/8/12 account milestones until a new week starts.
	counted, err := advanceRomeo567(ctx, tx, account, week, 0, 4)
	if err != nil {
		return nil, err
	}
	if counted {
		var total int
		err = tx.QueryRowContext(ctx, "SELECT SUM(n) FROM romeo567_progress WHERE account=? AND owner=0 AND spec=4", account).Scan(&total)
		if err != nil {
			return nil, err
		}
		for i := 4; i < len(romeo567Goals); i++ {
			if total == romeo567Goals[i] {
				claim.items = append(claim.items, attendanceItem{asset: romeo567Rewards[i]})
			}
		}
	}
	sent := make([]uint32, 0, len(claim.items))
	for _, it := range claim.items {
		if !(CNMail{Attachment: it.asset}).Supported() {
			return nil, fmt.Errorf("unsupported Romeo item %d", it.asset.Template)
		}
		sent = append(sent, it.asset.Template)
	}
	mail := LocalAttendanceResult{LocalAttendanceState: LocalAttendanceState{Through: e.At.Unix()}}
	if err = mail.deliver(ctx, tx, role, account, claim); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return sent, nil
}

func (s *Store) Romeo567Status(ctx context.Context, role int64, at time.Time) (string, error) {
	if role <= 0 || at.Unix() <= 0 {
		return "", fmt.Errorf("invalid Romeo status request")
	}
	if !romeo567Active(at) {
		return "罗米奥的同行冒险记录开放时间为2026年12月10日6时至2027年1月7日6时。", nil
	}
	n, err := s.romeoCounts567(ctx, role, romeo567Week(at))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("罗米奥 本周账号太初之路%d/50 角色征讨%d/2 军团%d/1 攻坚%d/1。账号本周计入%d/4，累计%d/12，满4、8、12项自动寄信。周四6点刷新。", n[0], n[1], n[2], n[3], n[4], min(n[5], 12)), nil
}
