package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Both activity records consume the same trusted login, clock, fatigue and
// dungeon settlement events as the adventure note. A pickup is not a clear.
type ProperDailyEvent = MiracleNoteEvent

const properDailySchema = `CREATE TABLE IF NOT EXISTS proper_daily_2026(account TEXT PRIMARY KEY,progress TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS proper_daily_actions_2026(role INTEGER NOT NULL,action TEXT NOT NULL,PRIMARY KEY(role,action))`
const properDailySelect = `SELECT c.account,c.level,COALESCE(p.progress,'{}') FROM characters c
 LEFT JOIN proper_daily_2026 p ON p.account=c.account WHERE c.account='local-stage1' AND c.id=?`

type properDailyState struct {
	Day, LastLogin                        int64
	LoginDays, Endkeeper, Online, Fatigue int
	Proper, Weeks                         int
}

func readProperDaily(row *sql.Row, at time.Time) (string, int, properDailyState, error) {
	var account, raw string
	var level int
	var s properDailyState
	if err := row.Scan(&account, &level, &raw); err != nil {
		return "", 0, s, err
	}
	day := (at.Unix() + 7200) / 86400 // CN 06:00, Thursday weekly reset.
	if json.Unmarshal([]byte(raw), &s) != nil || raw == "null" || day < 7 || day < s.Day || s.LastLogin > day ||
		s.LoginDays < 0 || s.LoginDays > 15 || s.Endkeeper < 0 || s.Endkeeper > 10 || s.Online < 0 || s.Online > 1800 ||
		s.Fatigue < 0 || s.Fatigue > 100 || s.Proper < 0 || s.Proper > 3 || s.Weeks < 0 || s.Weeks > 3 {
		return "", 0, s, fmt.Errorf("invalid weekly challenge progress")
	}
	if s.Day != day {
		s.Endkeeper = 0
	}
	if s.Day/7 != day/7 {
		s.Online, s.Fatigue, s.Proper = 0, 0, 0
	}
	s.Day = day
	return account, level, s, nil
}

func (s *Store) ProperDailyStatus(ctx context.Context, role int64, at time.Time) (string, error) {
	if _, err := s.db.ExecContext(ctx, properDailySchema); err != nil {
		return "", err
	}
	_, _, v, err := readProperDaily(s.db.QueryRowContext(ctx, properDailySelect, role), at)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("每周挑战 15级起推荐图 %d/3，达标 %d/3 周。千海天的冒险小惊喜 登录 %d/15 天，今日最终调律者 %d/10，本周疲劳 %d/100，在线 %d/30 分。达标发邮件。", v.Proper, v.Weeks, v.LoginDays, v.Endkeeper, v.Fatigue, v.Online/60), nil
}

// 0205_WeUpgradeRewards/WeUpgradeRewardsEvent.evt gives three identical
// 3-clear weekly targets and three distinct bonus milestones. Permanent mode
// keeps the bonus window open without looping the three account milestones.
// 0423_SurpriseReward/SurpriseReward.cos uses fixed dungeon 100005014 and
// a 60-second play-time tracker, independent of recommended dungeon status.
func (v *properDailyState) advance(e ProperDailyEvent, level int) []attendanceClaim {
	var rewards []attendanceClaim
	award := func(title string, id, n uint32, kind string, key int64) {
		asset := MailAttachment{Template: id, Count: n, Kind: kind}
		rewards = append(rewards, attendanceClaim{key: fmt.Sprintf("proper:%d:%d", id, key), title: title, items: []attendanceItem{{asset: asset}}})
	}
	const surprise = "千海天的冒险小惊喜"
	if e.Login && v.LastLogin != v.Day && v.LoginDays < 15 {
		v.LastLogin = v.Day
		v.LoginDays++
		if id := map[int]uint32{1: 490041771, 5: 490041779, 15: 490041780}[v.LoginDays]; id != 0 {
			kind := "[booster]"
			if v.LoginDays == 1 {
				kind = "[booster selection]"
			}
			award(surprise, id, 1, kind, 0)
		}
	}
	if e.Dungeon == 100005014 && len(e.Acquired) == 0 && v.Endkeeper < 10 {
		v.Endkeeper++
		if v.Endkeeper == 10 {
			award(surprise, 490041778, 1, "[booster]", v.Day)
		}
	}
	if v.Online < 1800 {
		v.Online += min(1800-v.Online, e.OnlineSeconds)
		if v.Online == 1800 {
			award(surprise, 490041777, 1, "[booster]", v.Day/7)
		}
	}
	if v.Fatigue < 100 {
		v.Fatigue += min(100-v.Fatigue, e.Fatigue)
		if v.Fatigue == 100 {
			award(surprise, 490041776, 1, "[expert town potion]", v.Day/7)
		}
	}
	if level >= 15 && e.ProperClear && v.Proper < 3 && v.Weeks < 3 {
		v.Proper++
		if v.Proper == 3 {
			v.Weeks++
			award("每周挑战", 490040874, 30, "[material]", int64(v.Weeks))
			award("每周挑战", 490041096+uint32(v.Weeks), 1, "[booster]", 0)
		}
	}
	return rewards
}

func (s *Store) RecordProperDaily(ctx context.Context, role int64, e ProperDailyEvent) ([]uint32, error) {
	if e.Fatigue < 0 || e.OnlineSeconds < 0 {
		return nil, fmt.Errorf("invalid proper daily counter")
	}
	if len(e.Acquired) > 0 || (!e.Login && e.Fatigue == 0 && e.OnlineSeconds == 0 && !e.ProperClear && e.Dungeon != 100005014) {
		return nil, nil
	}
	if role <= 0 || strings.TrimSpace(e.Key) == "" || e.At.Unix() <= 0 {
		return nil, fmt.Errorf("invalid proper daily action")
	}
	if _, err := s.db.ExecContext(ctx, properDailySchema); err != nil {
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
	res, err := tx.ExecContext(ctx, "INSERT INTO proper_daily_actions_2026(role,action) VALUES(?,?) ON CONFLICT DO NOTHING", role, e.Key)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); n == 0 || err != nil {
		return nil, err
	}
	account, level, v, err := readProperDaily(tx.QueryRowContext(ctx, properDailySelect, role), e.At)
	if err != nil {
		return nil, err
	}
	before := v
	rewards := v.advance(e, level)
	if v == before {
		if e.OnlineSeconds > 0 && !e.ProperClear && e.Dungeon == 0 && e.Fatigue == 0 {
			return nil, nil
		}
		return nil, tx.Commit()
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO proper_daily_2026(account,progress) VALUES(?,?)
 ON CONFLICT(account) DO UPDATE SET progress=excluded.progress`, account, string(encoded)); err != nil {
		return nil, err
	}
	var sent []uint32
	mail := LocalAttendanceResult{LocalAttendanceState: LocalAttendanceState{Through: e.At.Unix()}}
	for _, reward := range rewards {
		if err = mail.deliver(ctx, tx, role, account, reward); err != nil {
			return nil, err
		}
		sent = append(sent, reward.items[0].asset.Template)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return sent, nil
}
