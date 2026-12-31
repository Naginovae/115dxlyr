package main

import (
	"fmt"
	"time"

	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func (m *raidSession) judgmentCommand(id uint16) bool {
	if m.battle == nil || m.roster.State != 2 {
		return false
	}
	switch id {
	case 42, 46, 72, 2367:
		return true
	case 2089:
		return m.atCamp
	}
	return false
}

func judgmentAck(id uint16) []gamewire.RaidPacket {
	switch id {
	case 0:
		return nil
	case 72:
		return []gamewire.RaidPacket{gamewire.MichaelaRetreatAck()}
	}
	return []gamewire.RaidPacket{{Kind: 1, ID: id, Body: []byte{1}}}
}

func (m *raidSession) judgmentTravel(now time.Time, s *soloRun, town *world.Session, cur *tutorial.Session, id uint16, p []byte) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if !m.judgmentCommand(id) || !m.activeJudgment(now, s, town, cur) {
		return nil, nil, entryDenied("当前不在审判作战中。")
	}
	b := m.battle
	switch id {
	case 72, 42, 46:
		if id == 72 && !gamewire.IsMichaelaRetreat(p) || id == 42 && len(p) != 0 || id == 46 && (cur == nil || !cur.RaidRoomCleared) {
			return nil, nil, entryDenied("请使用作战地图的撤退按钮。")
		}
		if cur == nil {
			return nil, judgmentAck(id), nil
		}
		if m.judgmentBossCleared(cur) {
			s.nextAt = now
			return nil, judgmentAck(id), nil
		}
		return m.retreatJudgment(now, s, town, cur, id)
	case 2089:
		req, err := gamewire.DecodeMichaelaStart(p)
		if err != nil || req.Action != 1 {
			return nil, nil, entryDenied("请从营地继续当前审判。")
		}
	case 2367:
		if cur != nil && !cur.Loaded && m.location != 0 && len(p) == 16 && p[13] == 0 && p[14] == 0 && p[15] == 0 {
			return nil, judgmentAck(id), nil
		}
		if m.judgmentBossCleared(cur) {
			return nil, judgmentAck(id), nil
		}
	}
	loc := uint32(1)
	if id == 2367 {
		var err error
		loc, err = gamewire.DecodeMichaelaLocation(p)
		if err != nil {
			return nil, nil, entryDenied("无法识别审判作战位置。")
		}
	}
	if cur != nil && (loc == m.location || loc == 1 && m.location == 0) {
		return nil, judgmentAck(id), nil
	}
	if cur != nil && !cur.Loaded {
		return nil, nil, entryDenied("请等待审判地图加载。")
	}
	if m.location != 0 {
		if loc == 1 {
			return m.retreatJudgment(now, s, town, cur, id)
		}
		return nil, nil, entryDenied("请先撤退或通关，再选择新的作战地点。")
	}
	// Recompute elapsed ring timers before resolving a request from camp.
	// A refresh must never change the selected object during a fight.
	board, err := b.board.Advance(now.Sub(s.started))
	if err != nil {
		return nil, nil, err
	}
	view := judgmentView(board)
	target := m.judgment.Dungeons[m.judgment.Home]
	if loc != 1 {
		var ok bool
		target, ok = board.Target(loc)
		if !ok {
			return nil, nil, entryDenied("这个作战点已通关、尚未解锁或不属于当前阶段。")
		}
		if remaining := b.retry[b.cooldownKey(target.ID)].Sub(now); remaining > 0 {
			return nil, nil, entryDenied(fmt.Sprintf("该作战点还需等待 %d 秒才能重试，可先挑战其他地点。", (remaining+time.Second-1)/time.Second))
		}
	}
	next, install, err := m.judgmentScene(s, town, target)
	if err != nil {
		return nil, nil, err
	}
	from := m.judgment.Home
	if m.atCamp {
		from = 0
	}
	packets, err := view.TravelPackets(m.roster, from, target.ID, loc, install, now.Sub(s.started), m.atCamp)
	if err != nil {
		return nil, nil, err
	}
	if id == 2089 {
		if len(packets) == 0 || packets[0].ID != 2367 || packets[0].Kind != 1 {
			return nil, nil, fmt.Errorf("judgment camp missing travel acknowledgement")
		}
		packets[0] = judgmentAck(id)[0]
	}
	if board != b.board {
		refresh, e := view.RefreshPackets(m.roster, judgmentView(b.board))
		if e != nil {
			return nil, nil, e
		}
		packets = append(refresh, packets...)
	}
	if cur != nil {
		cur.Exit()
	}
	m.atCamp = false
	b.board = board
	if loc != 1 {
		m.location = loc
		s.encounter++
	}
	m.scheduleJudgment(s)
	return next, packets, nil
}

func (m *raidSession) retreatJudgment(now time.Time, s *soloRun, town *world.Session, cur *tutorial.Session, id uint16) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if cur == nil || !cur.Loaded || cur.RaidRoomCleared || !m.activeJudgment(now, s, town, cur) || id == 0 && !cur.PlayerDead() {
		return nil, nil, entryDenied("请等待当前房间加载完成再撤退。")
	}
	b := m.battle
	if b.board.Phase == 3 {
		return nil, judgmentAck(id), nil
	}
	if m.location == 0 {
		out := append(judgmentAck(id), exitSolo(cur, town, false)...)
		m.atCamp = true
		m.scheduleJudgment(s)
		return nil, out, nil
	}
	townPackets := michaelaTownPackets(town.Role, town.Position, false)
	out, err := judgmentView(b.board).RetreatPackets(m.roster, cur.Dungeon.ID, m.location, cur.RaidExitLife(), townPackets, now.Sub(s.started))
	if err != nil {
		return nil, nil, err
	}
	if len(out) == 0 || out[0].ID != 72 || out[0].Kind != 1 {
		return nil, nil, fmt.Errorf("missing judgment retreat acknowledgement")
	}
	out = append(judgmentAck(id), out[1:]...)
	wait := m.judgment.RetrySeconds[cur.Dungeon.ID]
	message := "已撤回营地，保留本次审判进度。可从作战地图重新挑战。"
	if wait > 0 {
		b.retry[b.cooldownKey(cur.Dungeon.ID)] = now.Add(time.Duration(wait) * time.Second)
		message = fmt.Sprintf("已撤回营地，保留审判进度。该作战点 %d 秒后可再次挑战。", wait)
	}
	b.coinsUsed += cur.RaidCoinsUsed()
	cur.Exit()
	m.location, m.atCamp = 0, true
	m.scheduleJudgment(s)
	return nil, append(out, soloNotice(m.roster.Actor, message)), nil
}
