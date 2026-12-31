package characters

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The 56.7.15 UI strings chn_2027_Newyear_Period and chn_2026_weekend_date
// both specify 12/24 through maintenance on 1/7. The control-panel start
// dates precede the playable event. Each CN game day starts at 06:00 UTC+8.
var year567Start = time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC).Unix()

const year567Day int64 = 86400

// 1224_NewYear/DailyMissionEvent.evt: repeated items on different calendar
// days are separate awards. Only on-time check-ins count towards milestones.
var year567Daily = [...]uint32{
	490044727, 490044728, 490044729, 490044729, 490044731, 490044727, 490044728,
	490044732, 490044733, 490044729, 490044729, 490044731, 490044727, 490044728,
}
var year567Totals = map[int]uint32{3: 490044738, 6: 490044739, 10: 490044742}

const year567Schema = "CREATE TABLE IF NOT EXISTS year567_2027(account TEXT PRIMARY KEY,progress TEXT NOT NULL);" +
	"CREATE TABLE IF NOT EXISTS year567_actions_2027(account TEXT,action TEXT,PRIMARY KEY(account,action)) WITHOUT ROWID"
const year567Read = "SELECT c.account,COALESCE(y.progress,'{}') FROM characters c LEFT JOIN year567_2027 y ON c.account=y.account WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%' AND c.level>=1"

type year567State struct {
	Checks [14]int // 0 = unsatisfied, 1 = signed on that game day, 2 = made up
	Online [6]year567Intervals
}

// Store the union of observed clock intervals. A retry or two characters on
// one account cannot count the same second twice. No idle time is inferred.
type year567Intervals [][2]int64

func (r year567Intervals) seconds() int64 {
	var n int64
	for _, v := range r {
		n += v[1] - v[0]
	}
	return min(n, 1800)
}

func (r *year567Intervals) add(lo, hi int64) {
	if hi <= lo || r.seconds() >= 1800 {
		return
	}
	v := append(*r, [2]int64{lo, hi})
	slices.SortFunc(v, func(a, b [2]int64) int { return cmp.Compare(a[0], b[0]) })
	merged := v[:0]
	for _, span := range v {
		if len(merged) == 0 || merged[len(merged)-1][1] < span[0] {
			merged = append(merged, span)
			continue
		}
		last := &merged[len(merged)-1]
		last[1] = max(last[1], span[1])
	}
	*r = merged
}

func readYear567(row *sql.Row) (string, year567State, error) {
	var raw, account string
	var v year567State
	if err := row.Scan(&account, &raw); err != nil {
		return "", v, err
	}
	if raw == "null" || json.Unmarshal([]byte(raw), &v) != nil {
		return "", v, fmt.Errorf("invalid year567 progress")
	}
	for _, flag := range v.Checks {
		if flag < 0 || flag > 2 {
			return "", v, fmt.Errorf("invalid year567 check-in")
		}
	}
	for _, day := range v.Online {
		var prev int64
		for _, span := range day {
			if span[0] < prev || span[0] >= span[1] || span[1] > year567Day {
				return "", v, fmt.Errorf("invalid weekend time")
			}
			prev = span[1]
		}
	}
	return account, v, nil
}

func (v year567State) counts() (normal, makeup int) {
	for _, flag := range v.Checks {
		switch flag {
		case 1:
			normal++
		case 2:
			makeup++
		}
	}
	return
}

func year567Reward(key string, id uint32) attendanceClaim {
	kind := "[booster]"
	switch id {
	case 490044728, 490044738:
		kind = "[booster selection]"
	case 490044731:
		kind = "[expert town potion]"
	}
	return attendanceClaim{key: "newyear2027:" + key, title: "迎新年签到享好礼", items: []attendanceItem{{asset: MailAttachment{Template: id, Kind: kind, Count: 1}}}}
}

func (v *year567State) sign(day int) []attendanceClaim {
	target := day
	if v.Checks[day] == 0 {
		v.Checks[day] = 1
	} else {
		// The action contains no day choice. Credit the earliest missed
		// calendar day, one per additional qualifying action.
		target = slices.Index(v.Checks[:day], 0)
		if target < 0 {
			return nil
		}
		v.Checks[target] = 2
	}
	rewards := []attendanceClaim{year567Reward(fmt.Sprintf("day:%d", target+1), year567Daily[target])}
	if target == day {
		n, _ := v.counts()
		if bonus := year567Totals[n]; bonus != 0 {
			rewards = append(rewards, year567Reward(fmt.Sprintf("total:%d", n), bonus))
		}
	}
	return rewards
}

// chn_2026_weekend_cal_explain_2: Saturday 06:00 to Tuesday 05:59.
// The .cos has three play-time milestones but every [reward] is 0,0.
var year567WeekendDays = [...]int{2, 3, 4, 9, 10, 11}

func (s *Store) RecordYear567(ctx context.Context, role int64, e CarnivalEvent) ([]uint32, error) {
	if e.OnlineSeconds < 0 {
		return nil, fmt.Errorf("negative year567 clock")
	}
	end := e.At.Unix() - year567Start
	start := end - int64(e.OnlineSeconds)
	sign := end >= 0 && end < 14*year567Day && (e.ProperClear || e.ConquestClear || strings.Contains(e.Chat, "2027"))
	online := e.OnlineSeconds > 0 && ((start < 5*year567Day && end > 2*year567Day) || (start < 12*year567Day && end > 9*year567Day))
	if !sign && !online {
		return nil, nil
	}
	if role <= 0 || strings.TrimSpace(e.Key) == "" {
		return nil, fmt.Errorf("invalid year567 action")
	}
	if _, err := s.db.ExecContext(ctx, year567Schema); err != nil {
		return nil, err
	}
	if sign {
		if err := s.OpenMail(ctx); err != nil {
			return nil, err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "INSERT INTO year567_actions_2027(account,action) SELECT account,? FROM characters WHERE id=? ON CONFLICT DO NOTHING", e.Key, role)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}
	account, v, err := readYear567(tx.QueryRowContext(ctx, year567Read, role))
	if err != nil {
		return nil, err
	}
	var rewards []attendanceClaim
	if sign {
		rewards = v.sign(int(end / year567Day))
	}
	if online {
		for i, day := range year567WeekendDays {
			offset := int64(day) * year567Day
			v.Online[i].add(max(0, start-offset), min(year567Day, end-offset))
		}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO year567_2027 VALUES(?,?) ON CONFLICT(account) DO UPDATE SET progress=excluded.progress", account, string(raw)); err != nil {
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
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return sent, nil
}

func (s *Store) Year567Status(ctx context.Context, role int64, at time.Time) (string, error) {
	elapsed := at.Unix() - year567Start
	if elapsed < 0 || elapsed >= 14*year567Day {
		return "迎新年签到与周末元气加油站开放时间为2026年12月24日6时至2027年1月7日6时。", nil
	}
	if _, err := s.db.ExecContext(ctx, year567Schema); err != nil {
		return "", err
	}
	_, v, err := readYear567(s.db.QueryRowContext(ctx, year567Read, role))
	if err != nil {
		return "", err
	}
	day := int(elapsed / year567Day)
	n, m := v.counts()
	status := "待签"
	if v.Checks[day] != 0 {
		status = "已签"
	}
	week := day / 7 * 3
	complete := 0
	for _, r := range v.Online[week : week+3] {
		if r.seconds() == 1800 {
			complete++
		}
	}
	weekend := "周六6时至周二6时"
	if i := slices.Index(year567WeekendDays[:], day); i >= 0 {
		t := v.Online[i].seconds()
		weekend = fmt.Sprintf("今日%d分%d秒/30分", t/60, t%60)
	}
	return fmt.Sprintf("迎新年第%d天%s，累计当日%d次，补签%d次。通关推荐或征讨，或发含2027的消息，先签到再补签，奖励寄信。周末元气加油站%s，本周达标%d/3天，仅计时。", day+1, status, n, m, weekend, complete), nil
}
