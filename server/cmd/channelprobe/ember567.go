package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"time"
)

func emberCourse567(r *catalog.EmberRules567) *conquestCourse {
	return &conquestCourse{ember: r, rule: catalog.Conquest{Content: catalog.Ember567Content, Channel: catalog.Ember567Channel, Name: "Ember Resistance", CounterDungeon: catalog.Ember567Counter, MinimumLevel: byte(r.Level), Fame: r.Fame, Capacity: 1, WeeklyEntries: uint16(r.Weekly), TimeLimitSeconds: r.TimeLimit, StartSeconds: 3, RewardSeconds: 3, DisconnectSeconds: 300, Recruiting: r.Recruit, Waiting: r.Wait}}
}
func (s *conquestSession) emberBoard() []gamewire.RaidPacket {
	if s.ember == nil {
		return nil
	}
	return []gamewire.RaidPacket{{ID: 2953, Body: gamewire.EmberState567(*s.ember)}}
}
func (s *conquestSession) emberTimer() time.Time {
	if s.ember == nil {
		return time.Time{}
	}
	r := s.ember
	if r.Phase == characters.EmberSucceeded567 {
		return s.nextAt
	}
	if r.Phase == characters.EmberFailed567 {
		return time.Time{}
	}
	at := r.Deadline
	for _, v := range []time.Time{r.MoveDue, r.CardDue, r.DisconnectDue, s.sceneDefeat()} {
		if !v.IsZero() && v.Before(at) {
			at = v
		}
	}
	if r.Phase == characters.EmberPreparing567 {
		at = r.Ready
	}
	return at
}
func (s *conquestSession) emberUpdate(now time.Time, c conquestClient, action string, d, m uint32, slot byte, card uint32) error {
	if s.ember == nil {
		return fmt.Errorf("ember missing run")
	}
	r, e := c.town.Store.EmberUpdate567(context.Background(), s.owner, s.run, c.course.ember, action, d, m, slot, card, now)
	if e != nil {
		return e
	}
	s.ember = &r
	s.stage = r.Stage
	return nil
}
func (s *conquestSession) emberEnter(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	r := s.ember
	if r == nil || r.Phase != characters.EmberFighting567 || r.Retreated || r.AwaitMove || r.Stage >= len(r.Route.Dungeons) {
		return nil, fmt.Errorf("ember scene unavailable")
	}
	d, ok := c.course.ember.Stages[r.Route.Dungeons[r.Stage]]
	if !ok {
		return nil, fmt.Errorf("ember source stage absent")
	}
	m := raidSession{roster: gamewire.RaidRoster{Actor: uint16(s.owner)}}
	scene, packets, e := m.scene(d, c.town.Position)
	if e != nil {
		return nil, e
	}
	scene.Store = c.town.Store
	scene.RaidExitAllowed = func([2]byte, [2]byte, bool) bool { return false }
	s.encounter++
	scene.SetLegionLife(fmt.Sprintf("%s-%d", s.run, s.encounter), 0, false)
	s.scene = scene
	s.phase = conquestPlaying
	s.stage = r.Stage
	s.paid = true
	return append(s.emberBoard(), packets...), nil
}
func (s *conquestSession) emberKill(now time.Time, c conquestClient, entity uint16) ([]gamewire.RaidPacket, error) {
	sc := s.scene
	r := s.ember
	if r == nil || sc == nil || s.phase != conquestPlaying || r.Retreated || r.AwaitMove || r.PendingBonus || !sc.Loaded || sc.PlayerDead() || sc.Role != s.owner || !sc.Dead[entity] || entity != 4096 || len(sc.Room.Monsters) != 1 {
		return nil, nil
	}
	if r.Stage >= len(r.Route.Dungeons) || sc.Dungeon.ID != r.Route.Dungeons[r.Stage] {
		return nil, fmt.Errorf("ember stale stage")
	}
	if e := s.emberUpdate(now, c, "kill", sc.Dungeon.ID, sc.Room.Monsters[0].Template, 0, 0); e != nil {
		return nil, e
	}
	sc.RaidRoomCleared = true
	out := []gamewire.RaidPacket{{ID: 31, Body: make([]byte, 4)}}
	if s.ember.Phase == characters.EmberSucceeded567 {
		s.phase = conquestCleared
		s.nextAt = now.Add(3 * time.Second)
	}
	return append(out, s.emberBoard()...), nil
}
func (s *conquestSession) emberTime(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if s.ember == nil {
		return nil, nil
	}
	if s.phase == conquestRewarded {
		return nil, nil
	}
	if s.ember.Phase == characters.EmberSucceeded567 {
		if s.nextAt.IsZero() || now.Before(s.nextAt) {
			return nil, nil
		}
		return s.emberResult(now, c)
	}
	if !s.sceneDefeat().IsZero() && !now.Before(s.sceneDefeat()) {
		if e := s.emberUpdate(now, c, "fail", 0, 0, 0, 0); e != nil {
			return nil, e
		}
	} else if e := s.emberUpdate(now, c, "tick", 0, 0, 0, 0); e != nil {
		return nil, e
	}
	if s.ember.Phase == characters.EmberFailed567 {
		out := s.emberBoard()
		out = append(out, s.leave(c, 0)...)
		return out, nil
	}
	if s.ember.Phase == characters.EmberFighting567 && !s.ember.Retreated && !s.ember.AwaitMove && (s.scene == nil || s.scene.Dungeon.ID != s.ember.Route.Dungeons[s.ember.Stage]) {
		return s.emberEnter(now, c)
	}
	return s.emberBoard(), nil
}
func (s *conquestSession) emberResult(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if s.ember == nil || s.ember.Phase != characters.EmberSucceeded567 {
		return nil, fmt.Errorf("ember no successful clear")
	}
	if s.result != nil {
		return s.result, nil
	}
	items, e := c.town.Store.EmberClaim567(context.Background(), s.owner, s.run, c.course.ember)
	if e != nil {
		return nil, e
	}
	count := uint32(1)
	if s.ember.Route.Bonus != 0 {
		count = 2
	}
	rs := []gamewire.LegionReward{{Item: c.course.ember.Booster, Quantity: count}, {Item: c.course.ember.Currency, Quantity: 1}}
	ps, e := gamewire.ConquestRewardPackets(uint16(s.owner), uint32(now.Sub(s.ember.Ready).Milliseconds()), rs)
	if e != nil {
		return nil, e
	}
	for _, item := range items {
		ps = append(ps, gamewire.RaidPacket{ID: 14, Body: gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(item)}, false)})
	}
	s.phase = conquestRewarded
	s.nextAt = time.Time{}
	s.result = append(ps, s.emberBoard()...)
	return s.result, nil
}
func (s *conquestSession) emberHandle(now time.Time, c conquestClient, id uint16, p []byte) ([]gamewire.RaidPacket, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	ctx := context.Background()
	r := c.course.ember
	if id == 12 {
		q, e := gamewire.DecodeConquestParty(p)
		if e != nil || q.Content != catalog.Ember567Content || q.Matching || s.key != 0 || c.town.Position.Area != r.Recruit.Area {
			return nil, fmt.Errorf("ember solo lobby only")
		}
		if e = c.eligible(); e != nil {
			return nil, e
		}
		active, e := c.town.Store.EmberActive567(ctx, c.role.ID, r, now)
		if e != nil {
			return nil, e
		}
		if active != nil && !active.Retreated {
			return nil, fmt.Errorf("ember active on another connection")
		}
		n, e := c.town.Store.EmberRemaining567(ctx, c.role.ID, r, now)
		if e != nil || n == 0 && active == nil {
			return nil, fmt.Errorf("ember weekly limit")
		}
		out, e := gamewire.ConquestPartyPackets(c.key, uint16(c.role.ID), p, n, n)
		if e != nil {
			return nil, e
		}
		*s = conquestSession{course: c.course, key: c.key, owner: c.role.ID, phase: conquestParty, party: append([]byte(nil), p...), view: gamewire.ConquestState{Content: catalog.Ember567Content}, ember: active, emberStore: c.town.Store}
		if active != nil {
			s.paid = true
			s.run = active.ID
			s.phase = conquestRetreated
			s.stage = active.Stage
			s.deadline = active.Deadline
		}
		out = append(out, gamewire.RaidPacket{ID: 2954, Body: gamewire.EmberMultiplier567(0, r.Reward)}, gamewire.RaidPacket{ID: 2956, Body: []byte{0, 0, 0}})
		out = append(out, legionMove(c.town, r.Wait.Area, r.Wait.X, r.Wait.Y)...)
		return append(out, s.emberBoard()...), nil
	}
	if s.key != c.key || s.owner != c.role.ID || s.course != c.course {
		return nil, fmt.Errorf("ember party absent")
	}
	switch id {
	case 2285:
		q, e := gamewire.DecodeConquestCommand(id, p)
		if e != nil || q.Content != catalog.Ember567Content || c.town.Position.Area != r.Wait.Area {
			return nil, fmt.Errorf("ember start invalid")
		}
		if e = c.eligible(); e != nil {
			return nil, e
		}
		ack := gamewire.ConquestStartResponse(0)
		if s.ember == nil {
			run := fmt.Sprintf("ember-%d-%d", s.owner, now.UnixNano())
			a, e := c.town.Store.BeginEmber567(ctx, s.owner, run, r, now)
			if e != nil {
				return nil, e
			}
			s.ember = &a
			s.run = run
			s.phase = conquestCountdown
			s.deadline = a.Deadline
			s.start = a.Ready
			s.paid = true
			return append([]gamewire.RaidPacket{ack}, s.emberBoard()...), nil
		}
		if s.ember.Retreated {
			if e = s.emberUpdate(now, c, "resume", 0, 0, 0, 0); e != nil {
				return nil, e
			}
			if !s.ember.AwaitMove && s.ember.Phase == characters.EmberFighting567 {
				out, e := s.emberEnter(now, c)
				return append([]gamewire.RaidPacket{ack}, out...), e
			}
		}
		return append([]gamewire.RaidPacket{ack}, s.emberBoard()...), nil
	case 2471:
		action, slot, card, e := gamewire.EmberCardRequest567(p)
		if e != nil {
			return nil, e
		}
		a := map[byte]string{1: "reroll", 2: "ui", 3: "pick"}[action]
		if s.scene == nil || !s.scene.Loaded || s.scene.PlayerDead() {
			return nil, fmt.Errorf("ember card outside active scene")
		}
		if e = s.emberUpdate(now, c, a, 0, 0, slot, card); e != nil {
			return nil, e
		}
		return s.emberBoard(), nil
	case 2472: // old client telemetry alone is not authoritative damage; never grants rewards
		if len(p) < 8 || len(p) > 32 || s.scene == nil || !s.scene.Loaded || s.scene.PlayerDead() || int64(binary.LittleEndian.Uint64(p)) < 0 {
			return nil, fmt.Errorf("ember damage report invalid")
		}
		return nil, nil
	case 2062:
		if len(p) != 48 || s.ember == nil || s.ember.Stage <= 0 || s.ember.Stage >= len(s.ember.Route.Dungeons) || binary.LittleEndian.Uint32(p[1:]) != s.ember.Route.Dungeons[s.ember.Stage] || s.ember.Retreated {
			return nil, fmt.Errorf("ember move source mismatch")
		}
		ack := gamewire.RaidPacket{Kind: 1, ID: 2062, Body: []byte{1}}
		if !s.ember.AwaitMove {
			return []gamewire.RaidPacket{ack}, nil
		}
		if e := s.emberUpdate(now, c, "move", s.ember.Route.Dungeons[s.ember.Stage], 0, 0, 0); e != nil {
			return nil, e
		}
		out, e := s.emberEnter(now, c)
		return append([]gamewire.RaidPacket{ack}, out...), e
	case 42, 72:
		if id == 42 && len(p) != 0 || id == 72 && !(gamewire.IsMichaelaRetreat(p) || len(p) >= 3 && p[0] == 1 && p[1] == 2) {
			return nil, fmt.Errorf("ember invalid retreat")
		}
		if s.ember == nil {
			return s.leave(c, id), nil
		}
		if s.ember.Phase == characters.EmberSucceeded567 {
			out, e := s.emberResult(now, c)
			if e != nil {
				return nil, e
			}
			return append(out, s.leave(c, id)...), nil
		}
		if e := s.emberUpdate(now, c, "retreat", 0, 0, 0, 0); e != nil {
			return nil, e
		}
		out := exitSolo(s.scene, c.town, id == 42)
		if id == 72 {
			out = append([]gamewire.RaidPacket{gamewire.MichaelaRetreatAck()}, out...)
		}
		s.scene = nil
		s.phase = conquestRetreated
		return append(out, s.emberBoard()...), nil
	case 13, 1736:
		if s.ember != nil && s.ember.Phase == characters.EmberSucceeded567 {
			out, e := s.emberResult(now, c)
			if e != nil {
				return nil, e
			}
			return append(out, s.leave(c, id)...), nil
		}
		if s.ember != nil {
			if e := s.emberUpdate(now, c, "fail", 0, 0, 0, 0); e != nil {
				return nil, e
			}
		}
		return s.leave(c, id), nil
	case 1646, 46:
		return s.emberResult(now, c)
	case 69, 70, 71, 1426:
		if s.ember == nil || s.ember.Phase != characters.EmberSucceeded567 {
			return nil, fmt.Errorf("ember no clear")
		}
		return gamewire.ConquestCardPackets(id), nil
	}
	return nil, fmt.Errorf("ember unsupported command")
}
