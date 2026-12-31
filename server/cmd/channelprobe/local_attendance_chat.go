package main

import (
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Chat uses one-based slot numbers. It submits exactly the same action as
// the native panel and never supplies a template or quantity.
func attendanceChatAction(fields []string) (characters.LocalAttendanceAction, bool) {
	var req characters.LocalAttendanceAction
	if len(fields) == 1 {
		return req, true
	}
	index := func(word string) uint32 {
		n, err := strconv.ParseUint(word, 10, 8)
		if err != nil {
			return 0
		}
		return uint32(n)
	}
	i := index(fields[len(fields)-1])
	if i == 0 {
		return req, false
	}
	cumulative := len(fields) == 3 && fields[1] == "累计"
	switch fields[0] {
	case "签到":
		req.Event, req.Group = 331, i-1
	case "在线":
		req.Event, req.Group, req.Index = 313, 1, i-1
		if cumulative {
			req.Group = 2
			return req, true
		}
	case "周签":
		req.Event, req.Group, req.Index = 387, 2, i
		if cumulative {
			req.Index += 100
			req.Confirm = req.Index
			return req, true
		}
	case "乐团":
		if len(fields) == 4 && fields[1] == "兑换" {
			v := index(fields[2])
			req.Event, req.Index, req.Confirm = 2833, v-1, i-1
			return req, v > 0 && v <= 5
		}
		req.Event, req.Group = 388, i-1
	}
	return req, len(fields) == 2
}

func (s *localAttendanceSession) chat(text string, now time.Time, send attendanceSender) (bool, error) {
	if s.plan == nil {
		return false, nil
	}
	fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(text), "/"))
	if len(fields) == 0 {
		return false, nil
	}
	cmd := fields[0]
	switch cmd {
	case "在线", "周签", "签到":
	case "乐团":
		if s.plan.Band == nil {
			return false, nil
		}
	default:
		return false, nil
	}
	notice := func(msg string) (bool, error) {
		body, err := gamewire.SystemNotice(uint16(s.role.ID), msg)
		if err != nil {
			return true, err
		}
		return true, send(0, 12, body)
	}
	req, ok := attendanceChatAction(fields)
	if !ok {
		return notice("请先发送 /" + cmd + " 查看活动进度和领取格式。")
	}
	if req.Event == 2833 {
		req.ExchangeKey = fmt.Sprintf("chat:%d:%d", s.role.ID, now.Unix())
	}
	v, err := s.update(now, req)
	if errors.Is(err, characters.ErrCNMailCapacity) {
		return notice("邮箱已满，请清理后再领。")
	}
	if err != nil {
		return true, err
	}
	if req.Event != 0 {
		switch {
		case v.Mailed:
			return notice("已发放奖励，请查收角色邮件。")
		case !v.Accepted:
			return notice("领取条件未满足或奖励已领，请发送 /" + cmd + " 查看。")
		case req.Event == 388:
			return notice(fmt.Sprintf("乐团任务已领取，当前能量 %d。", v.Band.Energy))
		default:
			return notice("已领取过本档奖励。")
		}
	}
	available := func(n uint32, claimed uint32) string {
		var list []string
		for i := uint32(0); i < n; i++ {
			if claimed&(1<<i) == 0 {
				list = append(list, strconv.Itoa(int(i+1)))
			}
		}
		if len(list) == 0 {
			return "无"
		}
		return strings.Join(list, "、")
	}
	switch cmd {
	case "签到":
		return notice(fmt.Sprintf("金秋签到 %d/%d 天，可领天数 %s。发送 /签到 1 领取第1天。", v.Daily.Days, len(s.plan.Attendance.Days), available(v.Daily.Days, v.Daily.Claimed)))
	case "在线":
		day := 0
		if v.Weekend {
			day = 1
		}
		h := s.plan.HoneyTime
		total := uint64(0)
		var daily, period uint32
		for _, tier := range h.Daily[day] {
			total += uint64(tier.DurationMilliseconds)
			if total <= uint64(v.Honey.Today)*1000 {
				daily++
			}
		}
		total = 0
		for _, tier := range h.Period {
			total += uint64(tier.DurationMilliseconds)
			if total <= uint64(v.Honey.Period)*1000 {
				period++
			}
		}
		return notice(fmt.Sprintf("畅享时光今日 %d 分钟，可领 %s，累计 %d 分钟，可领 %s。发送 /在线 1 或 /在线 累计 1 领取。", v.Honey.Today/60, available(daily, v.Honey.DailyMask), v.Honey.Period/60, available(period, v.Honey.PeriodMask)))
	case "周签":
		w := v.Weekly
		n := uint32(len(s.plan.PeriodConnection.Weeks))
		c := min(uint32(bits.OnesCount32(w.Signed)), uint32(len(s.plan.PeriodConnection.Rewards)))
		return notice(fmt.Sprintf("帕尼柏第 %d 周，在线 %d 分钟，可签 %s，累计可领 %s。发送 /周签 1 或 /周签 累计 1 领取。", w.Week, w.Seconds/60, available(n, (w.Signed|^w.Reached)>>1), available(c, w.Claimed>>1)))
	default:
		b := v.Band
		var mask uint32
		for i, spec := range s.plan.Band.Specs {
			if b.Collector[i] != 0 || b.Progress[i] < spec.Goal {
				mask |= 1 << i
			}
		}
		var costs []string
		for i, unlocked := range b.Unlocked {
			village := s.plan.Band.Town.Villages[i]
			if int(unlocked) < len(village) {
				costs = append(costs, fmt.Sprintf("%d区%d格需%d", i+1, unlocked+1, village[unlocked].Energy))
			}
		}
		if len(costs) == 0 {
			costs = append(costs, "第5区可重复兑换")
		}
		return notice(fmt.Sprintf("流浪乐团能量 %d，可领任务 %s。%s。发送 /乐团 1 领能量，/乐团 兑换 1 1 解锁第1区第1格。", b.Energy, available(10, mask), strings.Join(costs, "，")))
	}
}
