package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

// Only trusted server transitions can populate the gameplay fields. Guide
// selection in chat cannot provide dungeon IDs, counts, ranks or clear flags.
type MiracleNoteEvent struct {
	CarnivalEvent
	Login                              bool
	Dungeon, Conquest, Legion, Raid    uint32
	ProperKills, Disjoint, Disjoint115 int
	// Equipment acquired in the final tuner. Excludes rolls still on the ground.
	Acquired []catalog.Item
}

var miracleGuides = [5]string{
	"启示：怀纳千海之天。可在畅玩任务查看绑定角色，每个账号最多20个角色参与。通关进度每天最多计4次。",
	"深渊：通关最终调律者或调律之边界。最终调律者获得的装备可额外累计积分，套装装备与誓约、星蕴石分开统计。",
	"畅玩：100级起，本地每日计推荐图2次、消耗16疲劳、推荐图杀怪60、分解3件装备。每周计消耗156疲劳、征讨2次、军团和攻坚战各1次。",
	"征讨：在频道或冒险指南查找沉月湖、蔚蓝号、幽冥之女神殿、噩梦循环、星座灵龟大书库、叛教者城堡。每周最多计15次指南进度。",
	"军团与攻坚战：在频道和冒险指南查看入场条件。通关目标军团或攻坚战，每周最多计15次指南进度。",
}

func miracleGuideIndex(text string) int {
	words := strings.Fields(strings.TrimPrefix(strings.TrimSpace(text), "/"))
	if len(words) != 2 || (words[0] != "米拉蔻" && words[0] != "探索笔记") || len(words[1]) != 1 || words[1][0] < '1' || words[1][0] > '5' {
		return -1
	}
	return int(words[1][0] - '1')
}

func MiracleNoteGuide(text string) (string, bool) {
	if i := miracleGuideIndex(text); i >= 0 {
		return miracleGuides[i], true
	}
	return "", false
}

type miracleNoteState struct {
	Day             int64
	Tasks           [20]int
	Discoveries     [10]int
	Power           int
	Daily           [4]int
	DailyRevelation int
	WeeklyCaps      [5]int
	Week            carnivalWeek
}

func (s *miracleNoteState) refresh(at time.Time) error {
	// Shift the CN reset to midnight. The Unix epoch was a Thursday.
	day := at.Add(2*time.Hour).Unix() / 86400
	if day < 7 || day < s.Day {
		return fmt.Errorf("invalid miracle note day")
	}
	if day != s.Day {
		clear(s.Tasks[10:14])
		clear(s.Daily[:])
		s.DailyRevelation = 0
	}
	if s.Day/7 != day/7 {
		clear(s.Tasks[14:])
		clear(s.WeeklyCaps[:])
		s.Week = carnivalWeek{Week: day / 7}
	}
	s.Day = day
	return nil
}

func (s *miracleNoteState) apply(plan *catalog.MiracleNote, e MiracleNoteEvent, level int) (out []catalog.MiracleStep) {
	// Read the exact points and award of every crossed threshold, including
	// multiple milestones reached in one action. No selection box is unpacked.
	before := s.Power
	advance := func(v *int, delta int, steps []catalog.MiracleStep) {
		if delta <= 0 || len(steps) == 0 {
			return
		}
		end := steps[len(steps)-1].Goal
		after := *v + min(delta, end-*v)
		for _, x := range steps {
			if *v < x.Goal && after >= x.Goal {
				s.Power += x.Points
				if x.Item != 0 {
					out = append(out, x)
				}
			}
		}
		*v = after
	}
	task := func(i, n int) { advance(&s.Tasks[i], n, plan.Tasks[i]) }
	discover := func(i, n int) { advance(&s.Discoveries[i], n, plan.Discoveries[i]) }
	capWeek := func(i, limit int) int {
		if s.WeeklyCaps[i] >= limit {
			return 0
		}
		s.WeeklyCaps[i]++
		return 1
	}
	if i := miracleGuideIndex(e.Chat); i >= 0 {
		task(i, 1)
	}
	if e.Login && s.Tasks[10] == 0 {
		task(10, 1)
		task(14, 1)
		discover(0, 1)
	}
	if level >= 15 {
		if e.ProperClear {
			task(11, 1)
			discover(2, 1)
		}
		discover(1, e.ProperKills)
	}
	discover(3, e.OnlineSeconds)
	discover(4, e.Disjoint115)
	if len(e.Acquired) == 0 && e.Dungeon == 100005065 && s.Tasks[0] > 0 && s.DailyRevelation < 4 {
		task(5, 1)
		s.DailyRevelation++
	}
	if len(e.Acquired) == 0 && (e.Dungeon == 100005014 || e.Dungeon == 100005067 || e.Dungeon == 100005068) {
		if s.Tasks[1] > 0 {
			task(6, 1)
		}
		task(15, 1)
	}
	daily := 0
	if level >= 100 {
		values := [4]int{0, e.Fatigue, e.ProperKills, max(e.Disjoint, e.Disjoint115)}
		if e.ProperClear {
			values[0] = 1
		}
		for i, goal := range plan.DailyGoals {
			if s.Daily[i] >= goal {
				continue
			}
			s.Daily[i] += min(goal-s.Daily[i], values[i])
			if s.Daily[i] == goal {
				daily++
			}
		}
	}
	weekly := s.Week.advance(e.CarnivalEvent, level) + min(e.WeeklyMissions, 4)
	if s.Tasks[2] > 0 {
		task(7, weekly+daily)
	}
	task(12, daily)
	task(17, weekly)
	if e.ConquestClear {
		switch e.Conquest {
		case 24, 25, 26, 31, 35, 36:
			if s.Tasks[3] > 0 {
				task(8, capWeek(0, 15))
			}
			task(16, 1)
			discover(7, capWeek(2, 30))
		}
	}
	if e.LegionClear || e.RaidClear {
		if s.Tasks[4] > 0 {
			task(9, capWeek(1, 15))
		}
		task(18, 1)
		if e.LegionClear && (e.Legion == 106 || e.Legion == 107) {
			discover(8, capWeek(3, 15))
		}
		if e.RaidClear && !e.LegionClear && e.Raid >= 12 && e.Raid <= 14 {
			discover(9, capWeek(4, 15))
		}
	}
	if e.Dungeon == 100005014 {
		points := map[int32]int{2: 1, 3: 2, 6: 4, 4: 8, 8: 16}
		for _, item := range e.Acquired {
			rarity := catalog.SectionTokens(item.Source, "[rarity]")
			if item.ID == 0 || item.Stackable || len(rarity) != 1 || rarity[0].Type != 0 {
				continue
			}
			index := 5
			if item.Kind == "[oath]" || item.Kind == "[primer]" {
				index = 6
			}
			discover(index, points[rarity[0].Value])
		}
	}
	for _, v := range [][2]int{{10, 13}, {14, 19}} {
		goals := 0
		for i := v[0]; i < v[1]; i++ {
			if s.Tasks[i] == plan.Tasks[i][0].Goal {
				goals++
			}
		}
		task(v[1], goals-s.Tasks[v[1]])
	}
	for _, h := range plan.Hurdles {
		if before < h.Goal && s.Power >= h.Goal {
			out = append(out, h)
		}
	}
	return out
}

const miracleNoteSchema = `
 CREATE TABLE IF NOT EXISTS miracle_note_0423(account TEXT PRIMARY KEY, data TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS miracle_note_actions_0423(role INTEGER NOT NULL, action TEXT NOT NULL,
 PRIMARY KEY(role,action)) WITHOUT ROWID`
const miracleNoteSelect = `SELECT c.account,c.level,coalesce(n.data,'{}') FROM characters c
 LEFT JOIN miracle_note_0423 n ON c.account=n.account
 WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%'`

func readMiracleNote(row *sql.Row, now time.Time) (string, int, miracleNoteState, error) {
	var account, raw string
	var level int
	var state miracleNoteState
	if err := row.Scan(&account, &level, &raw); err != nil {
		return "", 0, state, err
	}
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return "", 0, state, err
	}
	err := state.refresh(now)
	return account, level, state, err
}

func (s *Store) MiracleNoteStatus(ctx context.Context, role int64, at time.Time) (string, error) {
	if _, err := s.db.ExecContext(ctx, miracleNoteSchema); err != nil {
		return "", err
	}
	_, _, state, err := readMiracleNote(s.db.QueryRowContext(ctx, miracleNoteSelect, role), at)
	if err != nil {
		return "", err
	}
	t := state.Tasks
	d := state.Daily
	return fmt.Sprintf("米拉蔻 探索力%d 今日推荐图%d/3 畅玩%d/4(图%d/2 疲劳%d/16 杀怪%d/60 分解%d/3) 本周登录%d/3 深渊%d/20 征讨%d/2 畅玩%d/4 军团攻坚%d/2。发送米拉蔻 1至5查看指南，达标自动寄信。", state.Power, t[11], t[12], d[0], d[1], d[2], d[3], t[14], t[15], t[16], t[17], t[18]), nil
}

func (s *Store) RecordMiracleNote(ctx context.Context, role int64, plan *catalog.MiracleNote, e MiracleNoteEvent) ([]uint32, error) {
	if plan == nil {
		return nil, nil
	}
	if e.Disjoint < 0 || e.WeeklyMissions < 0 || e.ProperKills < 0 || e.Disjoint115 < 0 || e.Fatigue < 0 || e.OnlineSeconds < 0 || role <= 0 || e.Key == "" || e.At.Unix() <= 0 {
		return nil, fmt.Errorf("invalid miracle note action")
	}
	if _, err := s.db.ExecContext(ctx, miracleNoteSchema); err != nil {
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
	res, err := tx.ExecContext(ctx, "INSERT INTO miracle_note_actions_0423(role,action) VALUES(?,?) ON CONFLICT DO NOTHING", role, e.Key)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}
	account, level, state, err := readMiracleNote(tx.QueryRowContext(ctx, miracleNoteSelect, role), e.At)
	if err != nil {
		return nil, err
	}
	prizes := state.apply(plan, e, level)
	raw, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO miracle_note_0423(account,data) VALUES(?,?) ON CONFLICT(account) DO UPDATE SET data=excluded.data", account, string(raw)); err != nil {
		return nil, err
	}
	var sent []uint32
	for i, p := range prizes {
		def := plan.Items[p.Item]
		a := MailAttachment{Template: def.ID, Kind: def.Kind, StackLimit: def.StackLimit, Count: p.Count}
		if !def.Stackable || a.Template != p.Item || !(CNMail{Attachment: a}).Supported() {
			return nil, fmt.Errorf("invalid miracle note gift %d", p.Item)
		}
		payload, err := json.Marshal(MailAssets{Items: []MailAttachment{a}})
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("miracle0423:%d:%d:%s", role, i, e.Key)
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
   VALUES(0,?,'米拉蔻','千海天探索笔记奖励，请查收。',?,1,?) RETURNING id`, role, e.At.Unix(), key).Scan(&id)
		if err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", id, string(payload)); err != nil {
			return nil, err
		}
		sent = append(sent, p.Item)
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return sent, nil
}
