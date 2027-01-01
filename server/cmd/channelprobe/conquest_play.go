package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func (s *conquestSession) setupBoard() {
	c := s.course.rule
	switch c.Content {
	case 24:
		for _, target := range []uint32{c.ForestNamed, c.LakeNamed, c.CampNamed, c.Gatekeeper} {
			for _, room := range s.mazes[0].Rooms {
				if slices.ContainsFunc(room.Monsters, func(m catalog.Monster) bool { return m.Template == target }) {
					s.view.Named = append(s.view.Named, gamewire.ConquestNamed{X: int32(room.X), Y: int32(room.Y)})
					break
				}
			}
		}
	case 35:
		copy(s.view.NamedMonsters[:], c.Rotations[s.view.Rotation])
		buffs := slices.Clone(c.RandomBuffs)
		rand.Shuffle(len(buffs), func(i, j int) { buffs[i], buffs[j] = buffs[j], buffs[i] })
		copy(s.view.Buffs[:], buffs)
	case 37:
		s.rollTrial()
	}
	s.setupEvents()
}

func (s *conquestSession) rollTrial() {
	s.view.SelectedGroup, s.view.SelectedIndex = 2, -1
	var total uint64
	normal := false
	for _, t := range s.course.rule.TrialOptions {
		if !t.Special {
			if !normal {
				s.view.NormalTrial = int32(t.Index)
				normal = true
			}
			continue
		}
		total += uint64(t.Weight)
	}
	if total == 0 {
		return
	}
	n := rand.Uint64N(total)
	for _, t := range s.course.rule.TrialOptions {
		if !t.Special {
			continue
		}
		if n < uint64(t.Weight) {
			s.view.SpecialTrial = int32(t.Index)
			return
		}
		n -= uint64(t.Weight)
	}
}

func (s *conquestSession) coinLimit() int {
	r := s.course.rule
	if r.Content == 24 && s.gateKilled {
		return min(int(r.SingleCoinLimit), int(r.CoinLimit)+int(r.GatekeeperBonusCoins))
	}
	return int(r.CoinLimit) + s.bonusCoins
}

func (s *conquestSession) stageRules(now time.Time) {
	c := s.course.rule
	switch c.Content {
	case 24:
		if s.stage == 1 && len(c.ZermioStops) > 0 {
			p := c.ZermioStops[0]
			s.view.Zermio = &[2]int32{int32(p[0]), int32(p[1])}
		}
	case 26:
		if s.stage == 1 && c.Phase1LimitSeconds > 0 {
			s.stageDeadline = now.Add(time.Duration(c.Phase1LimitSeconds) * time.Second)
			s.view.SubDeadline = uint32(s.stageDeadline.Unix())
		} else {
			s.view.SubDeadline = 0
		}
	case 37:
		if s.stage == 0 {
			return
		}
		limit := c.TrialSeconds(s.stage, s.view.SelectedGroup == 1, uint32(s.view.SelectedIndex))
		s.stageDeadline = now.Add(time.Duration(limit) * time.Second)
		if s.stageDeadline.After(s.deadline) {
			s.stageDeadline = s.deadline
		}
		s.view.CoinsUsed = min(s.view.CoinsUsed, uint32(max(0, s.coinLimit()-int(c.MinCoinLimit))))
	}
	s.stageEvents()
}

func (s *conquestSession) trialReady() bool {
	return s.view.Content == 37 && s.phase == conquestPlaying && s.scene != nil && s.scene.Loaded &&
		!s.scene.PlayerDead() && (s.stage == 0 || s.stage == int(s.view.ClearedFloors)) && s.view.ClearedFloors < 4
}
func (s *conquestSession) roomClear() bool {
	for _, m := range s.scene.Room.Monsters {
		if !s.scene.Dead[uint16(4096+m.Row)] {
			return false
		}
	}
	return true
}
func (s *conquestSession) allowMove(from, to [2]byte, _ bool) bool {
	if s.phase != conquestPlaying || s.scene == nil || s.scene.PlayerDead() || s.scene.RaidRoomCleared || from == to {
		return false
	}
	c := s.course.rule
	if c.Content != 33 && c.Content != 24 && !(c.Content == 26 && s.stage < 2) && !s.roomClear() {
		return false
	}
	if c.Content == 24 && s.stage == 0 && to == s.scene.Dungeon.Boss && !s.gateKilled {
		return false
	}
	return s.route[s.stage].AllowsMove(s.scene.Dungeon.MazeIndex, from, to)
}

func (s *conquestSession) loaded(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if c.course.dream != nil {
		return append(s.dreamBoard(now), gamewire.RaidPacket{ID: 2628}), nil
	}
	if c.course.ember != nil {
		return s.emberBoard(), nil
	}
	if s.phase != conquestPlaying || s.scene == nil || !s.scene.Loaded || s.scene.Role != s.owner {
		return nil, nil
	}
	r := s.course.rule
	room := s.scene.Room
	pos := [2]byte{room.X, room.Y}
	var out []gamewire.RaidPacket
	switch r.Content {
	case 35:
		if i := slices.Index(r.SavePoints, pos); i >= 0 && pos[0] > r.SavePoints[s.view.SavePoint][0] {
			s.view.SavePoint = byte(i)
		}
		if pos == s.scene.Dungeon.Boss && r.BossLimitSeconds != 0 && (!s.view.NamedKilled[1] || !s.view.NamedKilled[2]) && !s.view.TimeAttackFailed {
			if s.stageDeadline.IsZero() {
				s.stageDeadline = now.Add(time.Duration(r.BossLimitSeconds) * time.Second)
			}
			s.view.BossDeadline = uint32(min(s.deadline.Unix(), s.stageDeadline.Unix()))
		} else {
			s.stageDeadline = time.Time{}
			s.view.BossDeadline = 0
		}
	case 36:
		if room.X >= r.Phase1Start[0] {
			s.view.Floor = 1
		}
	case 37:
		if !s.stageDeadline.IsZero() {
			out = append(out, gamewire.LegionTimer(uint32(max(0, (s.stageDeadline.Sub(now)+time.Second-1)/time.Second)), now))
		}
	}
	if r.Content == 35 || r.Content == 26 {
		ev, err := s.eventLoad(now)
		if err != nil {
			return nil, err
		}
		out = append(out, ev...)
	}
	state, err := s.withBoard(now, out...)
	if err != nil {
		return nil, err
	}
	if c.course.worldBoss != nil && s.authenticWorldBossScene(c) {
		// The native N2763 reader applies damage only when the worldboss
		// object exists. C37 confirms the actual boss room has loaded;
		// send the cumulative gauge once again after its battle state.
		views, e := s.worldBossView(now, c, false)
		if e != nil {
			return nil, e
		}
		state = append(state, views[1])
	}
	return state, nil
}

// Only an accepted, previously live entity from this very room can advance
// a course. Selection, timeouts, client clear requests and C117 do not pay.
func (s *conquestSession) killed(now time.Time, c conquestClient, entity uint16) ([]gamewire.RaidPacket, error) {
	if c.course.dream != nil {
		return s.dreamKill(now, c, entity)
	}
	if c.course.ember != nil {
		return s.emberKill(now, c, entity)
	}
	scene := s.scene
	if scene == nil || s.phase != conquestPlaying || !s.paid || scene.Role != s.owner || !scene.Loaded || !scene.Dead[entity] || entity < 4096 || int(entity-4096) >= len(scene.Room.Monsters) {
		return nil, nil
	}
	m := scene.Room.Monsters[entity-4096]
	if m.Row != uint32(entity-4096) {
		return nil, fmt.Errorf("conquest actor slot mismatch")
	}
	r := s.course.rule
	if r.Content == 33 {
		// World boss is a timed contest; a death notice alone cannot award a score.
		scene.RaidRoomCleared = false
		return s.board(now)
	}
	xy := [2]byte{scene.Room.X, scene.Room.Y}
	if (r.Content == 25 || r.Content == 36) && s.roomClear() && xy != [2]byte{} && !slices.Contains(s.view.Cleared, xy) {
		limit := 10
		if r.Content == 36 {
			limit = 20
		}
		if len(s.view.Cleared) < limit {
			s.view.Cleared = append(s.view.Cleared, xy)
		}
	}
	switch r.Content {
	case 24:
		s.view.TroopScore = min(r.TroopMaxScore, s.view.TroopScore+r.TroopKillScore)
		s.view.FeverScore = min(r.FeverMaxScore, s.view.FeverScore+r.FeverKillScore)
		if s.stage == 0 {
			for i, n := range s.view.Named {
				if n.X == int32(xy[0]) && n.Y == int32(xy[1]) && m.Rank == 2 {
					s.view.Named[i].Killed = true
				}
			}
			if m.Template == r.Gatekeeper && !s.gateKilled {
				s.gateKilled = true
				scene.AddConquestCoins(max(0, s.coinLimit()-int(r.CoinLimit)))
			}
			if s.gateKilled && xy == scene.Dungeon.Boss && s.roomClear() {
				return s.enter(now, c, 1)
			}
			// The transition room is outside the five walkable rows of
			// Moon Lake. A client cannot walk through a missing grid door.
			if s.gateKilled && xy == [2]byte{0, 4} && scene.Dungeon.Boss == [2]byte{0, 5} && s.roomClear() {
				scene.RaidRoomCleared = false
				move, err := scene.WarpRaidRoom(scene.Dungeon.Boss)
				if err != nil {
					return nil, err
				}
				out := make([]gamewire.RaidPacket, 0, len(move))
				for _, p := range move {
					out = append(out, gamewire.RaidPacket{Kind: p.Kind, ID: p.ID, Body: p.Body})
				}
				return s.withBoard(now, out...)
			}
		} else if m.Template == r.Zermio {
			s.view.ZermioKilled = true
			s.view.ZermioHP = 0
			s.view.TroopScore = r.TroopMaxScore
		}
	case 26:
		s.eventKill(m.Template)
		if s.stage == 0 && s.view.MajorKilled[0] {
			return s.enter(now, c, 1)
		}
	case 35:
		s.eventKill(m.Template)
		for i, t := range s.view.NamedMonsters {
			if t == m.Template {
				s.view.NamedKilled[i] = true
			}
		}
	case 36:
		if m.Template == r.HiddenNamed {
			s.view.HiddenNamedAlive = false
		}
		if s.view.HiddenNamedAlive {
			rooms := map[[2]byte]bool{}
			for _, p := range s.view.Cleared {
				rooms[p] = true
			}
			if r.HiddenDisappears(rooms) {
				s.view.HiddenNamedAlive = false
				scene.Dungeon.Rooms = slices.Clone(scene.Dungeon.Rooms)
				for i, rm := range scene.Dungeon.Rooms {
					if [2]byte{rm.X, rm.Y} == r.HiddenPos && len(rm.Monsters) == 1 && rm.Monsters[0].Template == r.HiddenNamed {
						scene.Dungeon.Rooms[i].Monsters = nil
					}
				}
			}
		}
	}
	if !scene.RaidRoomCleared || m.Rank != 3 || !slices.Contains(s.route[s.stage].Bosses, m.Template) || xy != scene.Dungeon.Boss {
		// A named or event actor is not necessarily the route's actual boss.
		scene.RaidRoomCleared = false
		return s.board(now)
	}
	s.stageDeadline = time.Time{}
	notice := gamewire.RaidPacket{ID: 31, Body: gamewire.OrderClearNotice(uint32(now.Sub(s.start).Milliseconds()))}
	if r.Content == 37 {
		s.view.ClearedFloors = int32(s.stage)
		if s.stage < 4 {
			s.rollTrial()
			return s.withBoard(now, notice)
		}
	}
	if s.stage != len(s.route)-1 {
		return nil, fmt.Errorf("unexpected intermediate conquest boss")
	}
	s.phase = conquestCleared
	s.nextAt = now.Add(time.Duration(r.RewardSeconds) * time.Second)
	s.view.TimeMS = uint32(now.Sub(s.start).Milliseconds())
	if r.Content == 32 {
		s.view.KillScore = r.ActionPointKillMonster
		s.view.TimePenalty = catalog.NightmareTimePenalty(int64(s.view.TimeMS), r.ActionPointTimePenalty)
	}
	// Commit before the client can leave. The result packets may be requested
	// repeatedly but the item roll and its mail transaction are per run.
	if err := s.settle(c); err != nil {
		return nil, err
	}
	return s.withBoard(now, notice)
}

func (s *conquestSession) settle(c conquestClient) error {
	if s.phase != conquestCleared || s.scene == nil || !s.scene.RaidRoomCleared || s.scene.Role != s.owner || s.run == "" || !s.paid || s.stage != len(s.route)-1 {
		return fmt.Errorf("unconfirmed conquest clear")
	}
	if s.result != nil {
		return nil
	}
	if c.course.worldBoss != nil {
		return fmt.Errorf("world boss settlement must use actual damage endpoint")
	}
	if s.course.rule.Content == 32 {
		result, err := c.town.Store.SettleNightmareKnown(context.Background(), s.owner, characters.NightmareRecoveryUse{Run: s.run, Attempt: s.nightmareAttempt}, s.course.rule, s.scene.Dungeon.ID, s.view.Rotation, int64(s.view.TimeMS), s.view.DiePenalty, s.start.Add(time.Duration(s.view.TimeMS)*time.Millisecond))
		if err != nil {
			return err
		}
		s.view.KillScore, s.view.TimePenalty, s.view.PotionPenalty, s.view.DiePenalty = result.Kill, result.Time, result.Recovery, result.Death
		packets, err := gamewire.ConquestRewardPackets(uint16(s.owner), s.view.TimeMS, nil)
		if err != nil {
			return err
		}
		// Normal completion is reported through the native score/reward UI, not chat.
		fmt.Printf("nightmare known score settled role=%d run=%s dungeon=%d score=%d hit_verified=false ranking_verified=false\n", s.owner, s.run, s.scene.Dungeon.ID, result.KnownScore())
		s.result = packets
		return nil
	}
	if s.prize == nil {
		pool := s.course.loot
		items, err := pool.RollFor(nil, s.matching, s.scene.Dungeon.ID, c.role.Profession, c.role.Growth)
		if err != nil {
			return err
		}
		rows := make([]catalog.RaidReward, 0, len(items))
		for _, v := range items {
			row, ok := pool.Reward(v.Item)
			if !ok {
				return fmt.Errorf("unknown conquest item %d", v.Item)
			}
			row.Count = v.Count
			rows = append(rows, row)
		}
		s.prize, err = soloMail(rows)
		if err != nil {
			return err
		}
	}
	actual, _, err := c.town.Store.SettleConquest(context.Background(), s.owner, s.run, s.prize)
	if err != nil {
		return err
	}
	rewards := make([]gamewire.LegionReward, 0, len(actual))
	for _, a := range actual {
		rewards = append(rewards, gamewire.LegionReward{Item: a.Template, Quantity: a.Count})
	}
	packets, err := gamewire.ConquestRewardPackets(uint16(s.owner), s.view.TimeMS, rewards)
	if err != nil {
		return err
	}
	msg := "征讨完成，本期奖励次数已用完。"
	if len(actual) > 0 {
		msg = "征讨完成，奖励已发到角色邮箱。"
	}
	s.result = append(packets, soloNotice(uint16(s.owner), msg))
	return nil
}

func (s *conquestSession) resultPackets(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if s.phase == conquestRewarded {
		// The old Conquest115 RewardSent guard sends N34/N35 only once.
		// Stage60 sent C46 then C1646 10ms apart and reopened the card UI.
		if s.course.nightmareNative && s.course.rule.Content == 32 {
			return nil, nil
		}
		return s.result, nil
	}
	if err := s.settle(c); err != nil {
		return nil, err
	}
	s.phase, s.nextAt = conquestRewarded, time.Time{}
	return s.withBoard(now, slices.Clone(s.result)...)
}

func (s *conquestSession) onTime(now time.Time, c conquestClient) ([]gamewire.RaidPacket, error) {
	if c.course.dream != nil {
		return s.dreamTime(now, c)
	}
	if c.course.ember != nil {
		return s.emberTime(now, c)
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	at := s.timer()
	if at.IsZero() || now.Before(at) {
		return nil, nil
	}
	switch s.phase {
	case conquestCountdown:
		out, err := s.enter(now, c, 0)
		if err != nil {
			s.phase = conquestParty
			s.nextAt = time.Time{}
		}
		return out, err
	case conquestCleared:
		s.nextAt = now.Add(5 * time.Second)
		return s.resultPackets(now, c)
	}
	if !now.Before(s.deadline) {
		if c.course.worldBoss != nil && s.scene != nil && s.scene.Loaded && !s.scene.PlayerDead() && s.scene.Room.ID == s.worldBossRun.ClearMap && s.worldBossRun.Damage > 0 {
			return s.finishWorldBoss(now, c, 0)
		}
		if c.course.worldBoss != nil && s.authenticWorldBossScene(c) && s.worldBossRun.Damage > 0 {
			return s.endWorldBossContribution(now, c, 0)
		}
		out := []gamewire.RaidPacket{soloNotice(uint16(s.owner), "征讨时间已结束。")}
		if c.course.worldBoss != nil {
			left, e := s.leaveWorldBoss(now, c, 0)
			if e != nil {
				return nil, e
			}
			return append(out, left...), nil
		}
		return append(out, s.leave(c, 0)...), nil
	}
	if !s.stageDeadline.IsZero() && !now.Before(s.stageDeadline) {
		switch s.view.Content {
		case 37:
			s.rollTrial()
			return s.enter(now, c, 0)
		case 35:
			s.view.TimeAttackFailed = true
			s.view.BossDeadline = 0
		case 26:
			if s.stage == 1 {
				return s.enter(now, c, 2)
			}
		}
	}
	return s.retreat(now, c, 0)
}

func (s *conquestSession) handle(now time.Time, c conquestClient, id uint16, p []byte) ([]gamewire.RaidPacket, error) {
	if c.course.dream != nil {
		return s.dreamHandle(now, c, id, p)
	}
	if c.course.ember != nil {
		return s.emberHandle(now, c, id, p)
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	if c.course.worldBoss != nil && id >= 2350 && id <= 2353 {
		return s.worldBossCommand(now, c, id, p)
	}
	if id == 12 {
		return s.create(now, c, p)
	}
	if id == 2315 && c.course.rule.Content == 32 && len(p) <= 16 {
		slot := c.course.rule.Route(now)
		if len(slot) == 0 {
			return nil, fmt.Errorf("no monthly challenge")
		}
		rotation := c.course.rule.RotationIndex(now)
		v := gamewire.ConquestState{Content: 32, Dungeon: slot[0].DungeonID, Rotation: uint32(rotation)}
		period := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour).Format("M:2006-01")
		rows, err := c.town.Store.NightmareKnownScores(context.Background(), period, slot[0].DungeonID)
		if err != nil {
			return nil, err
		}
		var mine *characters.NightmareScoreRecord
		for i := range rows {
			if rows[i].Role == c.role.ID {
				mine = &rows[i]
				break
			}
		}
		out := []gamewire.RaidPacket{}
		if mine != nil {
			v.KillScore, v.TimePenalty, v.PotionPenalty, v.DiePenalty = mine.Kill, mine.Time, mine.Recovery, mine.Death
			rank, total := 0, 0
			for _, r := range rows {
				if r.Job == mine.Job && r.Growth == mine.Growth {
					total++
					if r.Role == mine.Role {
						rank = total
					}
				}
			}
			if rank > 0 {
				fmt.Printf("nightmare provisional placement role=%d rank=%d/%d score=%d hit_verified=false ranking_verified=false\n", c.role.ID, rank, total, mine.KnownScore())
			}
		}
		return append([]gamewire.RaidPacket{v.NightmareScore()}, out...), nil
	}
	if s.key != c.key || s.course != c.course || s.owner != c.role.ID {
		return nil, entryDenied("请先在当前征讨频道创建队伍。")
	}
	if c.course.nightmareNative && c.course.rule.Content == 32 && id == 72 {
		return s.nightmareNavigation567(now, c, p)
	}

	switch id {
	case 13, 1736:
		if c.course.worldBoss != nil && s.phase == conquestPlaying {
			return s.endWorldBossContribution(now, c, id)
		}
		if s.phase == conquestCleared && s.result == nil {
			if err := s.settle(c); err != nil {
				return nil, err
			}
		}
		if c.course.worldBoss != nil {
			return s.leaveWorldBoss(now, c, id)
		}
		return s.leave(c, id), nil
	case 42, 72:
		// Old self-repair navigation state2 is a result acknowledgement,
		// distinct from state1's real movement. Stage60 sends both.
		if c.course.worldBoss != nil && id == 72 && s.phase == conquestRewarded && s.worldBossRun.Verified && s.authenticWorldBossScene(c) && gamewire.IsWorldBossResultAck567(p) {
			return []gamewire.RaidPacket{gamewire.WorldBossResultAck567()}, nil
		}
		if id == 42 && len(p) != 0 || id == 72 && !(gamewire.IsMichaelaRetreat(p) || len(p) >= 3 && p[0] == 1 && p[1] == 2) {
			return nil, entryDenied("无效的撤退请求。")
		}
		if s.phase == conquestCleared || s.phase == conquestRewarded {
			if s.phase == conquestCleared && s.result == nil {
				if err := s.settle(c); err != nil {
					return nil, err
				}
			}
			if c.course.worldBoss != nil {
				return s.leaveWorldBoss(now, c, id)
			}
			return s.leave(c, id), nil
		}
		return s.retreat(now, c, id)
	case 1646, 46, 69, 70, 71, 1426:
		if s.phase != conquestCleared && s.phase != conquestRewarded {
			return nil, entryDenied("请先击败当前关卡的领主。")
		}
		if id == 1646 || id == 46 {
			return s.resultPackets(now, c)
		}
		return gamewire.ConquestCardPackets(id), nil
	}
	req, err := gamewire.DecodeConquestCommand(id, p)
	if err != nil {
		return nil, err
	}
	if req.Content != 0 && req.Content != s.view.Content {
		return nil, entryDenied("操作与当前征讨不符。")
	}
	if id == 2285 {
		return s.begin(now, c, req)
	}
	ack := gamewire.ConquestCommandResponse(id, req, 0)
	if id == 2316 && s.view.Content == 32 && s.paid && (s.phase == conquestPlaying || s.phase == conquestRetreated) {
		if !now.Before(s.deadline) {
			return nil, entryDenied("挑战时间已结束，请重新创建队伍。")
		}
		oldStart, oldEnd, oldView, oldAttempt := s.start, s.deadline, s.view, s.nightmareAttempt
		s.start, s.deadline = now, now.Add(time.Duration(s.course.rule.TimeLimitSeconds)*time.Second)
		s.view.DiePenalty, s.view.PotionPenalty, s.view.KillScore, s.view.TimePenalty, s.view.HitPenalty = 0, 0, 0, 0, 0
		s.nightmareAttempt = 0
		out, e := s.enter(now, c, 0)
		if e != nil {
			s.start, s.deadline, s.view, s.nightmareAttempt = oldStart, oldEnd, oldView, oldAttempt
			return nil, e
		}
		return append([]gamewire.RaidPacket{ack}, out...), nil
	}
	if s.phase != conquestPlaying || s.scene == nil || !s.scene.Loaded || s.scene.PlayerDead() {
		return nil, entryDenied("当前征讨场景尚未就绪。")
	}
	r := s.course.rule
	switch id {
	case 2422:
		if !s.trialReady() || req.Group == 0 && req.Index != s.view.NormalTrial || req.Group == 1 && req.Index != s.view.SpecialTrial {
			return nil, entryDenied("只能选择当前楼层提供的试炼。")
		}
		s.view.SelectedGroup, s.view.SelectedIndex = req.Group, req.Index
	case 2423:
		if !s.trialReady() {
			return nil, entryDenied("当前楼层尚未通关。")
		}
		if s.view.SelectedGroup == 2 {
			s.view.SelectedGroup, s.view.SelectedIndex = 0, s.view.NormalTrial
		}
		out, e := s.enter(now, c, int(s.view.ClearedFloors)+1)
		if e != nil {
			return nil, e
		}
		return append([]gamewire.RaidPacket{ack}, out...), nil
	case 2424:
	case 2268:
		if s.stage != 1 {
			return nil, entryDenied("当前阶段不能前往最终区域。")
		}
		out, e := s.enter(now, c, 2)
		if e != nil {
			return nil, e
		}
		return append([]gamewire.RaidPacket{ack}, out...), nil
	case 2269, 2270, 2271, 2272, 2273, 2372, 2392:
		return s.eventCommand(now, id, req)
	case 2275:
		room := s.scene.Room
		xy := [2]byte{room.X, room.Y}
		if req.X != int32(room.X) || req.Y != int32(room.Y) || !slices.Contains(r.Krakens[xy], req.ID) || int64(req.Value) <= 0 || req.Value > math.MaxInt64-s.view.KrakenValue ||
			!slices.ContainsFunc(room.Monsters, func(m catalog.Monster) bool {
				return m.Template == r.KrakenDeaths[req.ID] && !s.scene.Dead[uint16(4096+m.Row)]
			}) {
			return nil, entryDenied("当前区域没有对应的触手。")
		}
		s.view.KrakenValue += req.Value
	case 2277:
		if s.view.FeverScore == 0 {
			return nil, entryDenied("当前没有可消耗的狂热值。")
		}
		req.Value = uint64(s.view.FeverScore)
		s.view.FeverScore = 0
		ack = gamewire.ConquestCommandResponse(id, req, 0)
	case 2278:
		if s.stage != 1 || s.view.ZermioKilled {
			return nil, entryDenied("当前阶段不可更新领主状态。")
		}
		s.view.ZermioHP = req.Value
		return s.board(now)
	default:
		return nil, fmt.Errorf("unsupported conquest %d", id)
	}
	return s.withBoard(now, ack)
}

func conquestActor(p []byte) uint16 {
	if len(p) < 2 {
		return 0
	}
	return binary.LittleEndian.Uint16(p)
}
