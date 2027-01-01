package main

import (
	"context"
	"sync"
	"time"

	"dnflocal/internal/gamewire"
)

// A channel connection owns its run exclusively. On a disconnect only the
// decisions and remaining time survive. A live scene (and its Store, role,
// callbacks, actor positions and HP) never passes between connections.
type conquestBreak struct {
	until time.Time
	state conquestSession
}
type conquestResumes struct {
	mu   sync.Mutex
	held map[uint32]*conquestBreak
}

func (b *conquestResumes) disconnect(now time.Time, s *conquestSession) {
	if s != nil && s.dream != nil && s.dreamStore != nil {
		_, _ = s.dreamStore.UpdateDream567(context.Background(), s.owner, s.run, s.course.dream, "disconnect", 0, 0, 0, 0, now)
		return
	}
	if s != nil && s.ember != nil && s.emberStore != nil {
		_, _ = s.emberStore.EmberUpdate567(context.Background(), s.owner, s.run, s.course.ember, "disconnect", 0, 0, 0, 0, now)
		return
	}
	if s == nil || !s.paid || s.course == nil || s.course.worldBoss != nil || s.key == 0 || len(s.party) == 0 ||
		s.phase != conquestPlaying && s.phase != conquestRetreated || !now.Before(s.deadline) {
		return
	}
	until := now.Add(time.Duration(s.course.rule.DisconnectSeconds) * time.Second)
	if s.deadline.Before(until) {
		until = s.deadline
	}
	if !now.Before(until) {
		return
	}
	if s.scene != nil {
		s.view.CoinsUsed = s.coinsBefore + uint32(s.scene.RaidCoinsUsed())
		s.scene = nil
	}
	s.phase, s.nextAt, s.stageDeadline = conquestRetreated, time.Time{}, time.Time{}
	s.extra = conquestEvents{}
	if s.view.Content == 37 {
		s.stage = 0
		s.rollTrial()
	}
	key, drop := s.key, &conquestBreak{until, *s}
	*s = conquestSession{}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held == nil {
		b.held = make(map[uint32]*conquestBreak)
	}
	if last := b.held[key]; last != nil && last.state.start.After(drop.state.start) {
		return
	}
	b.held[key] = drop
	time.AfterFunc(until.Sub(now), func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.held[key] == drop {
			delete(b.held, key)
		}
	})
}

func (b *conquestResumes) restore(now time.Time, c conquestClient, s *conquestSession) ([]gamewire.RaidPacket, error) {
	if s.key != 0 || c.key == 0 || c.course == nil {
		return nil, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.held[c.key]
	if p == nil {
		return nil, nil
	}
	if !now.Before(p.until) {
		delete(b.held, c.key)
		return nil, nil
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	v := p.state
	if v.owner != c.role.ID || v.course != c.course || v.key != c.key {
		return nil, nil
	}
	rule := v.course.rule
	entries, rewards, err := c.town.Store.ConquestRemaining(context.Background(), v.owner, conquestAdmission(rule, v.mazes[0], c.names), now)
	if err != nil {
		return nil, err
	}
	out, err := gamewire.ConquestPartyPackets(v.key, uint16(v.owner), v.party, entries, rewards)
	if err != nil {
		return nil, err
	}
	board, err := v.board(now)
	if err != nil {
		return nil, err
	}
	delete(b.held, c.key)
	*s = v
	out = append(out, legionMove(c.town, rule.Waiting.Area, rule.Waiting.X, rule.Waiting.Y)...)
	out = append(out, board...)
	return append(out, soloNotice(uint16(v.owner), "已恢复征讨进度，点击开始可继续本局，原倒计时继续。")), nil
}
