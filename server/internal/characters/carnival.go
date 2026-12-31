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

// CarnivalEvent is produced by trusted gameplay handlers. Counts are deltas.
// WeeklyMissions counts only additional completions outside the four goals
// in carnivalWeek. Key identifies an operation, reused on retry. CalabashStage
// is reserved for an authoritative victory, not a stage requested by a client.
type CarnivalEvent struct {
	Key                                                   string
	At                                                    time.Time
	Chat                                                  string
	OnlineSeconds, Fatigue, WeeklyMissions, CalabashStage int
	ProperClear, PrimevalClear, ConquestClear, RaidClear  bool
	LegionClear                                           bool
	Fame                                                  uint32
}

type CarnivalInputError struct{ message string }

func (e *CarnivalInputError) Error() string { return e.message }
func carnivalInput(s string) error          { return &CarnivalInputError{s} }

const carnivalSlogan = "DNFU 嘉年华，我们明年见！"

func IsCarnivalSlogan(text string) bool { return strings.TrimSpace(text) == carnivalSlogan }

func carnivalCommand(text string) (string, []string) {
	words := strings.Fields(strings.TrimPrefix(strings.TrimSpace(text), "/"))
	if len(words) == 0 {
		return "", nil
	}
	switch words[0] {
	case "彩莲", "嘉年华":
		return words[0], words[1:]
	}
	return "", nil
}

func IsCarnivalCommand(text string) bool {
	cmd, _ := carnivalCommand(text)
	return cmd != "" || IsCarnivalSlogan(text)
}

// 56.5.15 Live/Event/Chn/2026/1126_SpecialMission/SpecialMission.evt.
// The order is the script index. Two tasks deliberately give the same box.
var carnivalMissions = [...]struct {
	goal int
	item uint32
}{
	{1, 490044387}, {1800, 490044379}, {5, 490044380}, {156, 490044381},
	{2, 490044382}, {1, 490044383}, {4, 490044386}, {1, 490044383}, {2, 490044378},
}

type carnivalPrize struct {
	sender      string
	item, count uint32
}

func (p carnivalPrize) attachment() MailAttachment {
	// 56.5.15 stackable metadata. All current awards omit [stack limit].
	var kind string
	switch p.item {
	case 490044378, 490044383, 490044386, 490044449, 490044450, 490044452:
		kind = "[booster selection]"
	case 490044380:
		kind = "[expert town potion]"
	case 490044381, 490044382, 490044448, 490044454:
		kind = "[etc]"
	case 490044455:
		kind = "[waste]"
	case 490044379, 490044387, 490044447, 490044451, 490044453, 490044456:
		kind = "[booster]"
	default:
		if p.item >= calabashFirstSlot && p.item < calabashFirstWeekly+calabashWeeks {
			kind = "[booster]"
		}
	}
	return MailAttachment{Template: p.item, Kind: kind, Count: p.count, StackLimit: catalog.EffectiveStackLimit(0)}
}

type carnivalState struct {
	Progress   [len(carnivalMissions)]int
	Attendance calabashAttendance
	Weekly     carnivalWeek
	Stage      int
}

// MainMissionSystem/Etc/WeeklyMissionSystem.etc: track only the four
// objectives supported by confirmed server events. These count towards
// mission 06, independently of the separate weekly board's reward claims.
type carnivalWeek struct {
	Week               int64
	Fame               uint32
	Raid, Legion       bool
	Fatigue, Conquests int
}

const (
	carnivalWeeklyLevel     = 100
	carnivalLegionFame      = 15538
	carnivalConquestFame    = 27666
	carnivalWeeklyFatigue   = 156
	carnivalWeeklyConquests = 2
)

func (w *carnivalWeek) advance(e CarnivalEvent, level int) int {
	if level < carnivalWeeklyLevel {
		return 0
	}
	w.Fame = max(w.Fame, e.Fame)
	completed := 0
	if e.LegionClear && !w.Legion && w.Fame >= carnivalLegionFame {
		w.Legion = true
		completed++
	}
	if e.RaidClear && !e.LegionClear && !w.Raid {
		w.Raid = true
		completed++
	}
	if w.Fatigue < carnivalWeeklyFatigue {
		w.Fatigue += min(e.Fatigue, carnivalWeeklyFatigue-w.Fatigue)
		if w.Fatigue == carnivalWeeklyFatigue {
			completed++
		}
	}
	if e.ConquestClear && w.Fame >= carnivalConquestFame && w.Conquests < carnivalWeeklyConquests {
		w.Conquests++
		if w.Conquests == carnivalWeeklyConquests {
			completed++
		}
	}
	return completed
}

func carnivalWeeklyQuery(args []string) bool { return len(args) == 1 && args[0] == "周常" }

func (w carnivalWeek) status(level int) string {
	if level < carnivalWeeklyLevel {
		return "角色达到100级后可参与每周畅玩任务。"
	}
	done := func(v bool) string {
		if v {
			return "已完成"
		}
		return "未完成"
	}
	return fmt.Sprintf("嘉年华周常 攻坚%s 军团%s(名望15538) 疲劳%d/156 征讨%d/2(名望27666)。周四6点重置。", done(w.Raid), done(w.Legion), w.Fatigue, w.Conquests)
}

func (c *carnivalState) apply(e CarnivalEvent, level int) ([]carnivalPrize, error) {
	cmd, args := carnivalCommand(e.Chat)
	if cmd == "嘉年华" && len(args) > 0 && !carnivalWeeklyQuery(args) {
		return nil, carnivalInput("发送 /嘉年华 或 /嘉年华 周常 查询进度。")
	}
	var prizes []carnivalPrize
	var complete bool
	if level >= calabashMinLevel && e.ProperClear {
		c.Attendance.clear()
	}
	if cmd == "彩莲" && len(args) > 0 {
		if level < calabashMinLevel {
			return nil, carnivalInput("角色达到15级后可参加彩莲签到。")
		}
		var err error
		prizes, complete, err = c.Attendance.choose(args)
		if err != nil {
			return nil, err
		}
	}
	if e.CalabashStage > c.Stage {
		if e.CalabashStage != c.Stage+1 {
			return nil, fmt.Errorf("calabash stage out of sequence")
		}
		c.Stage = e.CalabashStage
		prizes = append(prizes, calabashStagePrize(c.Stage))
	}
	one := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	weekly := c.Weekly.advance(e, level) + min(e.WeeklyMissions, carnivalMissions[6].goal)
	deltas := [len(carnivalMissions)]int{
		one(IsCarnivalSlogan(e.Chat)), e.OnlineSeconds, one(e.PrimevalClear), e.Fatigue,
		one(e.ConquestClear), one(e.RaidClear || e.LegionClear), weekly, one(e.CalabashStage == 1), one(complete),
	}
	for i, m := range carnivalMissions {
		if c.Progress[i] < 0 || c.Progress[i] > m.goal {
			return nil, fmt.Errorf("invalid carnival mission %d", i)
		}
		if deltas[i] == 0 || c.Progress[i] == m.goal {
			continue
		}
		c.Progress[i] += min(deltas[i], m.goal-c.Progress[i])
		if c.Progress[i] == m.goal {
			prizes = append(prizes, carnivalPrize{"DNFU嘉年华", m.item, 1})
		}
	}
	return prizes, nil
}

const carnivalSchema = `
 CREATE TABLE IF NOT EXISTS carnival_2026 (
  account TEXT PRIMARY KEY, progress TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS carnival_actions_2026 (
  role INTEGER NOT NULL, action TEXT NOT NULL,
  PRIMARY KEY(role,action)) WITHOUT ROWID`

const carnivalSelect = `SELECT c.account,c.level,coalesce(e.progress,'{}') FROM characters c
 LEFT JOIN carnival_2026 e ON e.account=c.account WHERE c.id=? AND c.account='local-stage1'`

func readCarnival(row *sql.Row, at time.Time) (string, int, carnivalState, error) {
	var state carnivalState
	var account, data string
	var level int
	if err := row.Scan(&account, &level, &data); err != nil {
		return "", 0, state, err
	}
	if err := json.Unmarshal([]byte(data), &state); err != nil {
		return "", 0, state, err
	}
	err := state.Attendance.refresh(at)
	if week := state.Attendance.Day / 7; state.Weekly.Week != week {
		state.Weekly = carnivalWeek{Week: week}
	}
	return account, level, state, err
}

// CarnivalStatus is a read-only view. Inspecting a week before playing
// never starts that account's rotating four-week attendance calendar.
func (s *Store) CarnivalStatus(ctx context.Context, role int64, at time.Time, text string) (string, error) {
	if _, err := s.db.ExecContext(ctx, carnivalSchema); err != nil {
		return "", err
	}
	_, level, state, err := readCarnival(s.db.QueryRowContext(ctx, carnivalSelect, role), at)
	if err != nil {
		return "", err
	}
	cmd, args := carnivalCommand(text)
	if cmd == "嘉年华" && carnivalWeeklyQuery(args) {
		return state.Weekly.status(level), nil
	}
	if cmd == "彩莲" {
		if level < calabashMinLevel {
			return "角色达到15级后可参加彩莲签到。", nil
		}
		return state.Attendance.status(), nil
	}
	p := state.Progress
	status := fmt.Sprintf("嘉年华 口号%d/1 在线%d/30分 太初%d/5 疲劳%d/156 征讨%d/2 军团攻坚%d/1 每周畅玩%d/4 葫芦首关%d/1 彩莲%d/2", p[0], p[1]/60, p[2], p[3], p[4], p[5], p[6], p[7], p[8])
	if p[0] == 0 {
		status += " 口号「" + carnivalSlogan + "」"
	}
	if p[6] < carnivalMissions[6].goal {
		status += " 发送「嘉年华 周常」查周任务。"
	}
	return status, nil
}

// CarnivalMissionStatus reports the original delivery, even if the envelope
// has been collected or the player switched roles. C680 is never a grant.
func (s *Store) CarnivalMissionStatus(ctx context.Context, role int64, at time.Time, index uint32) (string, bool, error) {
	if index >= uint32(len(carnivalMissions)) {
		return "", false, carnivalInput("嘉年华任务编号无效。")
	}
	if _, err := s.db.ExecContext(ctx, carnivalSchema); err != nil {
		return "", false, err
	}
	account, _, state, err := readCarnival(s.db.QueryRowContext(ctx, carnivalSelect, role), at)
	if err != nil {
		return "", false, err
	}
	names := [...]string{"口号", "在线", "太初之路", "消耗疲劳", "征讨", "军团或攻坚", "每周畅玩", "葫芦首关", "彩莲"}
	m, progress := carnivalMissions[index], state.Progress[index]
	if progress < 0 || progress > m.goal {
		return "", false, fmt.Errorf("invalid carnival mission progress %d", index)
	}
	prefix := fmt.Sprintf("嘉年华账号任务「%s」%d/%d。", names[index], progress, m.goal)
	if index == 1 {
		prefix = fmt.Sprintf("嘉年华账号在线 %d分%d秒/30分钟。", progress/60, progress%60)
	}
	if progress < m.goal {
		return prefix + "达成后奖励自动寄到当时在线的角色。", false, nil
	}
	// Old mail keys have no mission index. Avoid attributing an identical
	// box to a specific role if two missions have both awarded that box.
	for i, other := range carnivalMissions {
		if uint32(i) != index && other.item == m.item && state.Progress[i] == other.goal {
			return prefix + "奖励已自动发放，请查看完成任务时角色的邮件。", true, nil
		}
	}
	var recipient string
	var claimed bool
	err = s.db.QueryRowContext(ctx, `SELECT r.name, a.claimed
		FROM mail_text_v106 m JOIN mail_assets_v109 a ON a.mail_id=m.id
		JOIN characters r ON r.id=m.recipient_id
		WHERE r.account=? AND m.sender_id=0 AND m.request_key LIKE 'carnival2026:%'
		AND json_extract(a.payload,'$.Items[0].Template')=? ORDER BY m.id LIMIT 1`,
		account, m.item).Scan(&recipient, &claimed)
	if err == sql.ErrNoRows {
		return prefix + "已达成，找不到原邮件记录，请核对领取情况。", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if claimed {
		return prefix + fmt.Sprintf("角色「%s」已领取奖励，账号限领一次。", recipient), true, nil
	}
	return prefix + fmt.Sprintf("奖励已寄到角色「%s」，请在邮件箱领取。", recipient), true, nil
}

func (e CarnivalEvent) hasProgress() bool {
	if e.ProperClear || e.PrimevalClear || e.ConquestClear || e.RaidClear || e.LegionClear ||
		e.OnlineSeconds > 0 || e.Fatigue > 0 || e.WeeklyMissions > 0 || e.CalabashStage > 0 || IsCarnivalSlogan(e.Chat) {
		return true
	}
	cmd, args := carnivalCommand(e.Chat)
	return cmd != "" && len(args) > 0 && !(cmd == "嘉年华" && carnivalWeeklyQuery(args))
}

func (s *Store) RecordCarnival(ctx context.Context, role int64, e CarnivalEvent) ([]uint32, error) {
	if e.OnlineSeconds < 0 || e.Fatigue < 0 || e.WeeklyMissions < 0 || e.CalabashStage < 0 {
		return nil, fmt.Errorf("invalid carnival delta")
	}
	if !e.hasProgress() {
		return nil, nil
	}
	if role <= 0 || strings.TrimSpace(e.Key) == "" || e.At.Unix() <= 0 {
		return nil, fmt.Errorf("invalid carnival event")
	}
	if _, err := s.db.ExecContext(ctx, carnivalSchema); err != nil {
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
	// Take SQLite's write lock before loading account-wide progress.
	res, err := tx.ExecContext(ctx, `INSERT INTO carnival_actions_2026(role,action) VALUES(?,?)
 ON CONFLICT(role,action) DO NOTHING`, role, e.Key)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}
	account, level, state, err := readCarnival(tx.QueryRowContext(ctx, carnivalSelect, role), e.At)
	if err != nil {
		return nil, err
	}
	before := state
	prizes, err := state.apply(e, level)
	if err != nil {
		return nil, err
	}
	if before == state {
		// A capped or below-level clear must not become eligible by
		// replaying the same operation after a reset or level-up.
		if e.ProperClear || e.RaidClear || e.LegionClear || e.ConquestClear || e.Fatigue > 0 {
			return nil, tx.Commit()
		}
		return nil, nil
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	var saved string
	if err = tx.QueryRowContext(ctx, `INSERT INTO carnival_2026(account,progress) VALUES(?,?)
 ON CONFLICT(account) DO UPDATE SET progress=excluded.progress RETURNING account`, account, string(encoded)).Scan(&saved); err != nil {
		return nil, err
	}
	var sent []uint32
	for i, p := range prizes {
		item := p.attachment()
		if !(CNMail{Attachment: item}).Supported() {
			return nil, fmt.Errorf("invalid carnival item %d", p.item)
		}
		payload, err := json.Marshal(MailAssets{Items: []MailAttachment{item}})
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("carnival2026:%d:%d:%s", role, i, e.Key)
		var id int64
		if err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
  VALUES(0,?,?,?, ?,1,?) RETURNING id`, role, p.sender, p.sender+"活动奖励，请查收。", e.At.Unix(), key).Scan(&id); err != nil {
			return nil, err
		}
		if err = tx.QueryRowContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?) RETURNING mail_id`, id, string(payload)).Scan(&id); err != nil {
			return nil, err
		}
		sent = append(sent, p.item)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return sent, nil
}
