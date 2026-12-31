package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Derive the same match even if the player logs back in days later.
func championshipWinner567(v characters.ChampionshipVote567, now time.Time) (int, error) {
	day, session, round := v.Key/100, v.Key%100/10, v.Key%10
	if v.Key < 0 || day >= 28 || session > 2 || round > 3 || v.Match < 0 || v.Match >= 8>>round {
		return 0, fmt.Errorf("invalid championship bracket %d/%d", v.Key, v.Match)
	}
	start := time.Date(2026, 12, 10+day, 0, 0, 0, 0, cnTime567)
	m := championshipDraw567(start, session)[round][v.Match]
	if int(m.Left) != v.Player && int(m.Right) != v.Player {
		return 0, fmt.Errorf("player %d absent from match %d/%d", v.Player, v.Key, v.Match)
	}
	if now.Before(m.End) {
		return 0, nil
	}
	return int(m.Winner), nil
}

func (s *activitySession) settleChampionship567(now time.Time) {
	if s.store == nil {
		return
	}
	sent, err := s.store.SettleChampionship567(context.Background(), s.role, now, func(v characters.ChampionshipVote567) (int, error) {
		return championshipWinner567(v, now)
	})
	s.report("championship-settlement", err)
	if errors.Is(err, characters.ErrCNMailCapacity) {
		s.report("championship-notice", s.notice567("助威结算邮件待发，请清理邮箱后重新打开争霸赛。"))
	}
	if sent > 0 && s.log != nil {
		s.log(map[string]any{"kind": "championship_567_settlement", "role": s.role, "mails": sent})
	}
}

func fillChampionshipVotes567(b championshipBoard567, board, personal []byte, votes []characters.ChampionshipVote567) {
	read, put := binary.LittleEndian.Uint32, binary.LittleEndian.PutUint32
	current := int(read(personal))
	add := func(dst []byte, n uint32) { put(dst, read(dst)+n) }
	clear(personal[84:88])
	var lost [3][4]uint32
	for _, v := range votes {
		session, round := v.Key%100/10, v.Key%10
		if v.Key < 0 || v.Key/100 != current/100 || session > 2 || round > 3 || v.Match < 0 || v.Match >= 8>>round || v.Player < 1 || v.Player > 16 {
			continue
		}
		if v.Key == current && v.Match < len(b.Rounds[round]) {
			m := b.Rounds[round][v.Match]
			offset := 8 * v.Match
			if int(m.Right) == v.Player {
				offset += 4
			} else if int(m.Left) != v.Player {
				continue
			}
			add(board[91+offset:], v.Count)
			add(personal[4+offset:], v.Count)
		}
		idx := 15*session + [4]int{0, 8, 12, 14}[round] + v.Match
		personal[88+idx] = byte(v.Player)
		add(personal[68:], v.Count)
		winner := board[46+idx]
		if winner == 0 {
			continue
		}
		if winner == byte(v.Player) {
			add(personal[72:], v.Count)
			add(personal[80:], v.Count)
		} else {
			add(personal[76:], v.Count)
			lost[session][round] += v.Count
		}
	}
	for _, rounds := range lost {
		for _, n := range rounds {
			add(personal[84:], n/10)
		}
	}
}

func (s *activitySession) championshipVote567(body []byte, seq uint16, now time.Time) error {
	req := characters.LocalAttendanceAction{Event: 2877}
	reject := func(reason string) error {
		if err := s.send(1, 681, attendanceReply(681, req, 8)); err != nil {
			return err
		}
		return s.notice567(reason)
	}
	read := binary.LittleEndian.Uint32
	if len(body) != 32 || read(body[20:]) != 0 || binary.LittleEndian.Uint64(body[24:]) != 0 {
		return reject("助威请求格式不正确，请重新打开争霸赛。")
	}
	b := championshipAt567(now)
	if b.Phase != championshipVote567 {
		return reject("当前不在投票时间，每轮前45分钟可助威。")
	}
	if s.championshipLevel567 < 50 {
		return reject("角色达到50级才可助威。")
	}
	_, personal := championshipPanels567(b)
	key := int(read(personal))
	if s.store == nil || !s.championshipShown567 || key != s.championshipKey567 {
		return reject("请重新打开争霸赛，确认本轮对阵后再投票。")
	}
	// C681 sends a zero-based group followed by the actual NPC ID, not the side.
	v := characters.ChampionshipVote567{Key: key, Role: s.role, Match: int(read(body[8:])), Player: int(read(body[12:])), Count: read(body[16:])}
	if v.Match < 0 || v.Match >= len(b.Rounds[b.Round]) {
		return reject("该场对阵已变更，请刷新后重试。")
	}
	m := b.Rounds[b.Round][v.Match]
	if int(m.Left) != v.Player && int(m.Right) != v.Player {
		return reject("所选选手不在本组，请刷新后重试。")
	}
	if v.Count == 0 || v.Count > characters.ChampionshipVoteLimit567 {
		return reject("每位选手每轮可投入1至1000张助威券。")
	}
	receipt := fmt.Sprintf("%d:%d:%d", s.role, s.championshipLogin567, seq)
	ctx := context.Background()
	_, replay, err := s.store.CastChampionshipVote567(ctx, v, receipt)
	switch {
	case errors.Is(err, characters.ErrInsufficientStack):
		return reject("阿拉德争霸赛助威券不足，可前往助威券商店购买。")
	case errors.Is(err, characters.ErrChampionshipLimit567):
		return reject("同一账号每轮最多为一名选手投入1000张助威券。")
	case errors.Is(err, characters.ErrChampionshipConflict567):
		return reject("本组已投票，追加助威请选择同一位选手。")
	case err != nil:
		s.report("championship-vote", err)
		return reject("助威未提交，请重新打开争霸赛。")
	}
	if s.log != nil {
		s.log(map[string]any{"kind": "championship_567_vote", "role": s.role, "key": key, "match": v.Match, "player": v.Player, "count": v.Count, "replay": replay})
	}
	ack := attendanceReply(681, req, 0)
	copy(ack[5:], body[4:20])
	if err = s.send(1, 681, ack); err != nil {
		return err
	}
	items, err := s.store.Items(ctx, s.role)
	if err != nil {
		return err
	}
	gold, err := s.store.Gold(ctx, s.role)
	if err != nil {
		return err
	}
	if err = s.send(0, 13, gamewire.MainInventorySnapshot(items, gold)); err != nil {
		return err
	}
	return s.pushChampionship567(b)
}
