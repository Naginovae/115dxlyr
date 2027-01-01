package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
	"slices"
	"time"
)

func dreamCourse567(r *catalog.DreamTowerRules567) *conquestCourse {
	return &conquestCourse{dream: r, rule: catalog.Conquest{Content: catalog.DreamTower567Content, Channel: catalog.DreamTower567Channel, Name: "Dream Tower", MinimumLevel: byte(r.Level), Fame: r.Fame, Capacity: 1, Recruiting: r.Recruit, Waiting: r.Wait}}
}
func (s *conquestSession) dreamBoard(now time.Time) []gamewire.RaidPacket {
	if s.dream == nil {
		return nil
	}
	return []gamewire.RaidPacket{{ID: 2627, Body: gamewire.DreamState567(*s.dream, now)}, {ID: 2629, Body: gamewire.DreamMilestones567(s.dream.Progress)}}
}
func (s *conquestSession) dreamTimer() time.Time {
	if s.dream == nil {
		return time.Time{}
	}
	r := s.dream
	if r.Phase == 3 {
		return s.nextAt
	}
	if r.Phase == 5 {
		return time.Time{}
	}
	at := r.Deadline
	if r.Phase == 1 {
		at = r.Ready
	}
	for _, v := range []time.Time{r.DisconnectDue, s.sceneDefeat()} {
		if !v.IsZero() && v.Before(at) {
			at = v
		}
	}
	return at
}
func (s *conquestSession) dreamUpdate(now time.Time, c conquestClient, op string, mapID, row, mon, coins uint32) error {
	if s.dream == nil {
		return fmt.Errorf("no Dream Tower run")
	}
	r, e := c.town.Store.UpdateDream567(context.Background(), s.owner, s.run, c.course.dream, op, mapID, row, mon, coins, now)
	if e != nil {
		return e
	}
	s.dream = &r
	return nil
}
func (s *conquestSession) dreamEnter(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if s.dream == nil || s.dream.Phase != 2 || s.dream.Retreated {
		return nil, fmt.Errorf("dream scene unavailable")
	}
	fl := c.course.dream.Floors[s.dream.Floor-1]
	m := raidSession{roster: gamewire.RaidRoster{Actor: uint16(s.owner)}}
	scene, packets, e := m.scene(fl.Dungeon, c.town.Position)
	if e != nil {
		return nil, e
	}
	scene.Store = c.town.Store
	s.encounter++
	s.coinsBefore = s.dream.Coins
	scene.SetLegionLife(fmt.Sprintf("%s-%d", s.run, s.encounter), max(0, 64-int(s.dream.Coins)), false)
	scene.RaidExitAllowed = func(from, to [2]byte, _ bool) bool {
		if !fl.Exits[catalog.ConquestWarp{From: from, To: to}] || s.dream.Phase != 2 || scene.PlayerDead() {
			return false
		}
		for _, m := range scene.Room.Monsters {
			if m.Team != 0 && !scene.Dead[uint16(4096+m.Row)] {
				return false
			}
		}
		return true
	}
	s.scene = scene
	s.phase = conquestPlaying
	s.stage = int(s.dream.Floor)
	s.paid = true
	return append(s.dreamBoard(now), packets...), nil
}
func (s *conquestSession) dreamKill(now time.Time, c conquestClient, entity uint16) ([]gamewire.RaidPacket, error) {
	sc := s.scene
	if s.dream == nil || s.dream.Phase != 2 || sc == nil || !sc.Loaded || sc.PlayerDead() || sc.Role != s.owner || !sc.Dead[entity] || entity < 4096 || int(entity-4096) >= len(sc.Room.Monsters) {
		return nil, nil
	}
	m := sc.Room.Monsters[entity-4096]
	if e := s.dreamUpdate(now, c, "kill", sc.Room.ID, m.Row, m.Template, 0); e != nil {
		return nil, e
	}
	if s.dream.Phase == 3 {
		sc.RaidRoomCleared = true
		s.phase = conquestCleared
		s.nextAt = now.Add(3 * time.Second)
		return append([]gamewire.RaidPacket{{ID: 31, Body: make([]byte, 4)}}, s.dreamBoard(now)...), nil
	}
	sc.RaidRoomCleared = false
	return s.dreamBoard(now), nil
}
func (s *conquestSession) dreamTime(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if s.dream == nil || s.phase == conquestRewarded {
		return nil, nil
	}
	if s.dream.Phase == 3 {
		if !s.nextAt.IsZero() && !now.Before(s.nextAt) {
			return s.dreamResult(now, c)
		}
		return nil, nil
	}
	if !s.sceneDefeat().IsZero() && !now.Before(s.sceneDefeat()) {
		if e := s.dreamUpdate(now, c, "fail", 0, 0, 0, 0); e != nil {
			return nil, e
		}
	} else if e := s.dreamUpdate(now, c, "tick", 0, 0, 0, 0); e != nil {
		return nil, e
	}
	if s.dream.Phase == 5 {
		out := s.dreamBoard(now)
		return append(out, s.leave(c, 0)...), nil
	}
	if s.dream.Phase == 2 && !s.dream.Retreated && s.scene == nil {
		return s.dreamEnter(now, c)
	}
	return s.dreamBoard(now), nil
}
func (s *conquestSession) dreamResult(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if s.dream == nil || s.dream.Phase != 3 {
		return nil, fmt.Errorf("dream no verified clear")
	}
	if s.result != nil {
		return s.result, nil
	}
	it, e := c.town.Store.ClaimDream567(context.Background(), s.owner, s.run, c.course.dream)
	if e != nil {
		return nil, e
	}
	var rewards []gamewire.LegionReward
	if len(it) > 0 {
		var count uint32
		for _, m := range c.course.dream.Floors[s.dream.Floor-1].Milestones {
			count += m.Count
		}
		rewards = []gamewire.LegionReward{{Item: c.course.dream.RewardItem, Quantity: count}}
	}
	ps, e := gamewire.ConquestRewardPackets(uint16(s.owner), s.dream.Elapsed*1000, rewards)
	if e != nil {
		return nil, e
	}
	for _, item := range it {
		ps = append(ps, gamewire.RaidPacket{ID: 14, Body: gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(item)}, false)})
	}
	month, e := c.town.Store.DreamMonthly567(context.Background(), s.owner, now)
	if e != nil {
		return nil, e
	}
	ps = append(ps, gamewire.RaidPacket{ID: 2630, Body: gamewire.DreamResult567(*s.dream)}, gamewire.RaidPacket{ID: 2626, Body: gamewire.DreamTown567(month, s.dream)})
	s.phase = conquestRewarded
	s.nextAt = time.Time{}
	s.result = append(ps, s.dreamBoard(now)...)
	return s.result, nil
}
func (s *conquestSession) dreamHandle(now time.Time, c conquestClient, id uint16, p []byte) ([]gamewire.RaidPacket, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	ctx := context.Background()
	rules := c.course.dream
	if id == 2282 {
		if len(p) > 16 {
			return nil, fmt.Errorf("dream town sync extent")
		}
		records, e := c.town.Store.DreamMonthly567(ctx, c.role.ID, now)
		if e != nil {
			return nil, e
		}
		return []gamewire.RaidPacket{{ID: 2626, Body: gamewire.DreamTown567(records, s.dream)}}, nil
	}
	if id == 12 {
		q, e := gamewire.DecodeConquestParty(p)
		if e != nil || q.Content != catalog.DreamTower567Content || q.Matching || s.key != 0 || c.town.Position.Area != rules.Recruit.Area {
			return nil, fmt.Errorf("dream solo lobby only")
		}
		if e = c.eligible(); e != nil {
			return nil, e
		}
		if q.Selection != 0 && (q.Selection < 100004196 || q.Selection > 100004205) {
			return nil, fmt.Errorf("dream floor outside source")
		}
		active, e := c.town.Store.ActiveDream567(ctx, c.role.ID, now)
		if e != nil {
			return nil, e
		}
		if active != nil && !active.Retreated {
			return nil, fmt.Errorf("dream active on another connection")
		}
		out, e := gamewire.ConquestPartyPackets(c.key, uint16(c.role.ID), p, 99, 1)
		if e != nil {
			return nil, e
		}
		*s = conquestSession{course: c.course, key: c.key, owner: c.role.ID, phase: conquestParty, party: append([]byte(nil), p...), view: gamewire.ConquestState{Content: catalog.DreamTower567Content}, dream: active, dreamStore: c.town.Store, dreamSelection: q.Selection}
		if active != nil {
			s.phase = conquestRetreated
			s.run = active.ID
			s.paid = true
			s.stage = int(active.Floor)
			s.deadline = active.Deadline
		}
		records, e := c.town.Store.DreamMonthly567(ctx, c.role.ID, now)
		if e != nil {
			return nil, e
		}
		out = append(out, gamewire.RaidPacket{ID: 2626, Body: gamewire.DreamTown567(records, active)})
		return append(out, legionMove(c.town, rules.Wait.Area, rules.Wait.X, rules.Wait.Y)...), nil
	}
	if s.key != c.key || s.owner != c.role.ID || s.course != c.course {
		return nil, fmt.Errorf("dream party missing")
	}
	switch id {
	case 2285:
		q, e := gamewire.DecodeConquestCommand(id, p)
		if e != nil || q.Content != catalog.DreamTower567Content || c.town.Position.Area != rules.Wait.Area {
			return nil, fmt.Errorf("dream invalid start")
		}
		if e = c.eligible(); e != nil {
			return nil, e
		}
		ack := gamewire.ConquestStartResponse(0)
		if s.dream == nil {
			floor := uint32(0)
			if s.dreamSelection != 0 {
				floor = s.dreamSelection - 100004195
			} else {
				rows, e := c.town.Store.DreamMonthly567(ctx, s.owner, now)
				if e != nil {
					return nil, e
				}
				floor = 10
				for n := uint32(1); n <= 10; n++ {
					if !slices.ContainsFunc(rows, func(v characters.DreamFloorRecord567) bool { return v.Floor == n && v.Cleared }) {
						floor = n
						break
					}
				}
			}
			run := fmt.Sprintf("dream-%d-%d", s.owner, now.UnixNano())
			r, e := c.town.Store.BeginDream567(ctx, s.owner, run, floor, rules, now)
			if e != nil {
				return nil, e
			}
			s.dream = &r
			s.run = run
			s.phase = conquestCountdown
			s.paid = true
			s.deadline = r.Deadline
			s.stage = int(floor)
			return append([]gamewire.RaidPacket{ack}, s.dreamBoard(now)...), nil
		}
		if s.dream.Retreated {
			if e = s.dreamUpdate(now, c, "resume", 0, 0, 0, 0); e != nil {
				return nil, e
			}
			if s.dream.Phase == 2 {
				out, e := s.dreamEnter(now, c)
				return append([]gamewire.RaidPacket{ack}, out...), e
			}
		}
		return append([]gamewire.RaidPacket{ack}, s.dreamBoard(now)...), nil
	case 2281:
		x, e := gamewire.DecodeDreamHP567(p)
		if e != nil || s.dream == nil || s.scene == nil || !s.scene.Loaded || !slices.Contains(rules.Floors[s.dream.Floor-1].Bosses, x.Monster) {
			return nil, fmt.Errorf("dream HP report invalid")
		}
		return s.dreamBoard(now), nil // Never grant progress/score from client HP report
	case 2283:
		if len(p) < 72 || len(p) > 80 || s.dream == nil || s.dream.Phase != 3 {
			return nil, fmt.Errorf("dream score requires actual clear")
		}
		return s.dreamResult(now, c)
	case 42, 72:
		if id == 42 && len(p) != 0 || id == 72 && !(gamewire.IsMichaelaRetreat(p) || len(p) >= 3 && p[0] == 1 && p[1] == 2) {
			return nil, fmt.Errorf("dream retreat extent")
		}
		if s.dream == nil {
			return s.leave(c, id), nil
		}
		if s.dream.Phase == 3 {
			out, e := s.dreamResult(now, c)
			if e != nil {
				return nil, e
			}
			return append(out, s.leave(c, id)...), nil
		}
		if e := s.dreamUpdate(now, c, "retreat", 0, 0, 0, 0); e != nil {
			return nil, e
		}
		out := exitSolo(s.scene, c.town, id == 42)
		if id == 72 {
			out = append([]gamewire.RaidPacket{gamewire.MichaelaRetreatAck()}, out...)
		}
		s.scene = nil
		s.phase = conquestRetreated
		return append(out, s.dreamBoard(now)...), nil
	case 13, 1736:
		if s.dream != nil {
			if s.dream.Phase == 3 {
				out, e := s.dreamResult(now, c)
				if e != nil {
					return nil, e
				}
				return append(out, s.leave(c, id)...), nil
			}
			if e := s.dreamUpdate(now, c, "fail", 0, 0, 0, 0); e != nil {
				return nil, e
			}
		}
		return s.leave(c, id), nil
	case 1646, 46:
		return s.dreamResult(now, c)
	case 69, 70, 71, 1426:
		if s.dream == nil || s.dream.Phase != 3 {
			return nil, fmt.Errorf("dream no clear")
		}
		return gamewire.ConquestCardPackets(id), nil
	}
	return nil, fmt.Errorf("dream unsupported command")
}
