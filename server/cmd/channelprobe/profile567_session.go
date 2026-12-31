package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Reuse the original return anchor only when it points at Seria's room.
// The normal town validation and relogin code still runs afterwards.
func rehome567(saved, spawn characters.Position) characters.Position {
	if saved.Town != catalog.Destiny3Town {
		return saved
	}
	if back := saved.Return; back != nil && back.Town == 38 && back.Area == 1 && back.Return != nil && back.Return.Town != catalog.Destiny3Town {
		return *back
	}
	return spawn
}

func (s *activitySession) claimAscension567(source string) {
	if !s.v567 || s.role == 0 {
		return
	}
	s.ascensionSource567 = source
	sent, err := s.store.ClaimAscension567(context.Background(), s.role, source)
	s.report("ascension-quest", err)
	if sent && s.log != nil {
		s.log(map[string]any{"kind": "ascension_567_mail", "role": s.role, "item": 490044794})
	}
	s.report("ascension-panel", s.syncAscension567(source, time.Now()))
}

func (s *activitySession) romeo567(e characters.MiracleNoteEvent) {
	if !s.v567 {
		return
	}
	ids, err := s.store.RecordRomeo567(context.Background(), s.role, e)
	s.report("romeo", err)
	if err == nil && s.attendance.plan != nil {
		s.report("romeo-panel", s.pushRomeoPanel567(e.At))
	}
	if len(ids) > 0 && s.log != nil {
		s.log(map[string]any{"kind": "romeo_567_mail", "role": s.role, "items": ids})
	}
}

func (s *activitySession) year567(e characters.CarnivalEvent) error {
	ids, err := s.store.RecordYear567(context.Background(), s.role, e)
	if len(ids) > 0 && s.log != nil {
		s.log(map[string]any{"kind": "year_567_mail", "role": s.role, "items": ids})
	}
	if err == nil && (e.ProperClear || e.ConquestClear || e.Chat != "") && s.attendance.plan != nil {
		s.report("new-year-panel", s.pushYearPanel567(e.At))
	}
	return err
}

func (s *activitySession) handle567(ctx context.Context, text string, now time.Time, seq uint16) (bool, error) {
	var msg string
	var err error
	switch strings.TrimPrefix(text, "/") {
	case "新活动", "新版活动":
		msg = "新版活动可输入「新年」「罗米奥」「周末」「登仙录」「争霸赛」「倒计时」查看。发送含2027的普通聊天可签到。"
	case "新年", "新年签到", "周末", "周末元气加油站":
		s.tick(now, true)
		msg, err = s.store.Year567Status(ctx, s.role, now)
	case "罗米奥", "罗米奥的同行冒险记录":
		msg, err = s.store.Romeo567Status(ctx, s.role, now)
	case "登仙录", "引途秘卷":
		msg = "115级在赛丽亚房间按F1，打开事件任务。依次完成「逆溯星河」「天命之使者」「两盏灵茶」「登仙前夜」。中断后找赛丽亚选择区域移动，进入事件任务专属城镇。奖励每账号邮寄一次。"
	case "争霸赛", "阿拉德争霸赛":
		msg = championship567(now)
	case "倒计时", "跨年倒计时":
		msg = "跨年倒计时对应2027年1月1日零点，动画由客户端显示。"
	default:
		if !strings.Contains(text, "2027") {
			return false, nil
		}
		err = s.year567(characters.CarnivalEvent{Key: fmt.Sprintf("year:%d:%d", now.UnixNano(), seq), At: now, Chat: text})
		// Ordinary greetings must still reach the original chat path.
		if strings.TrimPrefix(text, "/") != "2027" {
			s.report("new-year-chat", err)
			return false, nil
		}
		if err == nil {
			msg, err = s.store.Year567Status(ctx, s.role, now)
		}
	}
	if err != nil {
		s.report("command-567", err)
		msg = "活动操作暂未完成，请稍后重试。"
	}
	notice, err := gamewire.SystemNotice(uint16(s.role), msg)
	if err != nil {
		return true, err
	}
	return true, s.send(0, 12, notice)
}

func championship567(now time.Time) string {
	b := championshipAt567(now)
	if !b.Active {
		return "阿拉德争霸赛开放时间为2026年12月10日6时至2027年1月7日6时。"
	}
	if b.Phase == championshipWait567 || b.Phase == championshipResults567 {
		return "阿拉德争霸赛要求50级，每天12点、16点、20点开赛。每轮前45分钟可投票，整点结算。"
	}
	round := [...]string{"16强", "8强", "4强", "决赛"}[b.Round]
	phase := "投票"
	if b.Phase == championshipFight567 {
		phase = "比赛"
	} else if b.Phase == championshipLock567 {
		phase = "锁票"
	}
	return fmt.Sprintf("阿拉德争霸赛第%d场%s，%s阶段。单人服助威成功返还所投券，每轮失败累计每10张得1个观战爆竹，邮件发放。", 1+b.Session, round, phase)
}
