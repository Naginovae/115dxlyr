package main

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

type conquestPhase byte

const (
	conquestIdle conquestPhase = iota
	conquestParty
	conquestCountdown
	conquestPlaying
	conquestRetreated
	conquestCleared
	conquestRewarded
)

type conquestSession struct {
	dream                                  *characters.DreamRun567
	dreamStore                             *characters.Store
	dreamSelection                         uint32
	ember                                  *characters.EmberRun567
	emberStore                             *characters.Store
	course                                 *conquestCourse
	key                                    uint32
	owner                                  int64
	matching                               bool
	party                                  []byte
	phase                                  conquestPhase
	view                                   gamewire.ConquestState
	route                                  []catalog.ConquestStage
	mazes                                  []catalog.Dungeon
	stage                                  int
	run                                    string
	encounter                              int
	paid                                   bool
	scene                                  *tutorial.Session
	start, deadline, stageDeadline, nextAt time.Time
	coinsBefore                            uint32
	extra                                  conquestEvents
	prize                                  []characters.MailAttachment
	result                                 []gamewire.RaidPacket
	gateKilled                             bool
	bonusCoins                             int
	nightmareAttempt                       uint32
	nightmareCombat                        nightmareCombatObservation567
	worldBossMode                          uint32
	worldBossRun                           characters.WorldBossRun
	worldBossLastPoll                      [32]byte
	worldBossLastPollBody                  []byte
	worldBossHasPoll                       bool
	worldBossExit                          *worldBossExitPoll567
}

type conquestClient struct {
	course     *conquestCourse
	role       *characters.Role
	town       *world.Session
	key        uint32
	names      *sql.DB
	blocked    bool
	connection string
}

func (s *conquestSession) handles(id uint16, p []byte) bool {
	if s.course != nil && s.course.dream != nil && (id == 2281 || id == 2282 || id == 2283) {
		return true
	}
	if s.course != nil && s.course.ember != nil && (id == 2471 || id == 2472 || id == 2062) {
		return true
	}
	switch id {
	case 12, 2315:
		return true
	case 2285:
		return len(p) != 0 // empty C2285 is the ordinary exit briefing
	case 2423:
		return s.view.Content == 37 && s.phase == conquestPlaying
	case 13, 1736, 1646, 2268, 2269, 2270, 2271, 2272, 2273, 2275, 2277, 2278, 2316, 2372, 2392, 2422, 2424:
		return s.key != 0
	case 42, 72:
		return s.scene != nil || s.phase == conquestRewarded
	case 46, 69, 70, 71, 1426:
		return s.phase == conquestRewarded || s.phase == conquestCleared
	}
	return false
}

func (s *conquestSession) board(now time.Time) ([]gamewire.RaidPacket, error) {
	if s.dream != nil {
		return s.dreamBoard(now), nil
	}
	if s.ember != nil {
		return s.emberBoard(), nil
	}
	until := s.deadline
	switch s.phase {
	case conquestCountdown:
		s.view.Phase = 1
		until = s.nextAt
	case conquestPlaying, conquestRetreated:
		s.view.Phase = 2
	case conquestCleared:
		s.view.Phase, s.view.Outcome = 3, 1
	case conquestRewarded:
		s.view.Phase, s.view.Outcome = 5, 1
	}
	s.view.Retreated = s.phase == conquestRetreated
	if !until.IsZero() {
		s.view.Deadline = until.Unix()
		s.view.RemainingSeconds = uint32(max(0, (until.Sub(now)+time.Second-1)/time.Second))
	}
	if s.scene != nil {
		s.view.CoinsUsed = s.coinsBefore + uint32(s.scene.RaidCoinsUsed())
		s.view.RemainingCoins = uint32(max(0, s.coinLimit()-int(s.view.CoinsUsed)))
	}
	s.eventTimers(now)
	if s.view.Content == 32 && s.nightmareAttempt != 0 && s.scene != nil && s.scene.Store != nil {
		n, err := s.scene.Store.NightmareRecoveryCount(context.Background(), s.owner, characters.NightmareRecoveryUse{Run: s.run, Attempt: s.nightmareAttempt})
		if err != nil {
			return nil, err
		}
		s.view.PotionPenalty = n * s.course.rule.ActionPointPotionPenalty
	}
	if s.course != nil && s.course.worldBoss != nil && !s.start.IsZero() {
		s.view.TimeMS = uint32(max(0, now.Sub(s.start).Milliseconds()))
	}
	return s.view.Packets()
}

func (s *conquestSession) withBoard(now time.Time, out ...gamewire.RaidPacket) ([]gamewire.RaidPacket, error) {
	state, err := s.board(now)
	if err != nil {
		return nil, err
	}
	return append(out, state...), nil
}

func (s *conquestSession) timer() time.Time {
	if s.dream != nil {
		return s.dreamTimer()
	}
	if s.ember != nil {
		return s.emberTimer()
	}
	at := s.nextAt
	if s.phase == conquestPlaying || s.phase == conquestRetreated {
		for _, v := range []time.Time{s.deadline, s.stageDeadline, s.sceneDefeat()} {
			if !v.IsZero() && (at.IsZero() || v.Before(at)) {
				at = v
			}
		}
	}
	return at
}
func (s *conquestSession) sceneDefeat() time.Time {
	if s.scene != nil {
		return s.scene.LegionDefeatAt()
	}
	return time.Time{}
}

func conquestAdmission(r catalog.Conquest, d catalog.Dungeon, names *sql.DB) characters.ConquestAdmission {
	return characters.ConquestAdmission{Content: r.Content, CounterDungeon: r.CounterDungeon, WeeklyEntries: r.WeeklyEntries, WeeklyRewards: r.WeeklyRewards, Fatigue: r.Fatigue, Costs: orderEntryCosts(d, names)}
}

func (c conquestClient) validate() error {
	if c.blocked || c.course == nil || c.role == nil || c.role.ID < 1 || c.role.ID >= 65535 || c.key == 0 || c.town == nil || c.town.Store == nil || !c.town.Transient || c.town.Role.ID != c.role.ID || c.town.Position.Town != c.course.rule.Recruiting.Town {
		return entryDenied("请在对应的征讨频道操作。")
	}
	return nil
}

func (c conquestClient) eligible(at ...time.Time) error {
	now := time.Now()
	if len(at) > 0 {
		now = at[0]
	}
	rule := c.course.rule
	if c.course.nightmareDynamicFame != nil && rule.Content == 32 {
		snapshot, err := c.course.nightmareDynamicFame.resolve(now)
		if err != nil {
			return entryDenied("噩梦挑战本月本地名望快照尚未就绪，请稍后重试。")
		}
		rule.Fame = snapshot.Fame
	}
	if c.role.Level < rule.MinimumLevel || c.role.Fame < rule.Fame {
		return entryDenied(fmt.Sprintf("%s需要%d级、名望%d，当前名望%d。", rule.Name, rule.MinimumLevel, rule.Fame, c.role.Fame))
	}
	if rule.RequiredQuest != 0 {
		if c.town.Catalog == nil {
			return fmt.Errorf("missing quest source")
		}
		list, err := c.town.Store.Quests(context.Background(), c.role.ID, c.town.Catalog.Source.Checksum)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(list, func(q characters.QuestState) bool {
			return uint32(q.ID) == rule.RequiredQuest && q.Status == "completed" && q.Remaining == 0
		}) {
			if rule.RequiredQuest == 22600 {
				return entryDenied("请按顺序完成外传任务 22599、22600，再创建噩梦队伍。")
			}
			return entryDenied(fmt.Sprintf("%s需要先完成前置任务 %d。", rule.Name, rule.RequiredQuest))
		}
	}
	return nil
}

func (s *conquestSession) create(now time.Time, c conquestClient, p []byte) ([]gamewire.RaidPacket, error) {
	req, err := gamewire.DecodeConquestParty(p)
	if err != nil {
		return nil, err
	}
	rule := c.course.rule
	if req.Content != rule.Content || s.key != 0 || c.town.Position.Area != rule.Recruiting.Area {
		return nil, entryDenied("请在对应的征讨招募区创建队伍。")
	}
	if err = c.eligible(now); err != nil {
		return nil, err
	}
	entries, rewards := byte(1), byte(1)
	if c.course.worldBoss == nil {
		entries, rewards, err = c.town.Store.ConquestRemaining(context.Background(), c.role.ID, conquestAdmission(rule, catalog.Dungeon{}, nil), now)
	}
	if err != nil {
		return nil, err
	}
	if entries == 0 {
		return nil, entryDenied("该征讨地下城本周入场次数已用完。")
	}
	out, err := gamewire.ConquestPartyPackets(c.key, uint16(c.role.ID), p, entries, rewards)
	if err != nil {
		return nil, err
	}
	// A local town actor starts the native party HUD with the original town
	// shared display percent. Actual combat health is client-owned and never
	// overwritten with this endpoint during battle.
	peer, err := gamewire.TownPartySelfPeer567(uint16(c.role.ID), 100)
	if err != nil {
		return nil, err
	}
	out = append([]gamewire.RaidPacket{peer}, out...)
	mode := s.worldBossMode
	if c.course.worldBoss != nil && req.Selection != 0 {
		_, selectedMode, _, ok := c.course.worldBoss.Dungeon(req.Selection)
		if !ok {
			return nil, fmt.Errorf("invalid world boss dungeon selection")
		}
		mode = uint32(selectedMode)
	}
	*s = conquestSession{worldBossMode: mode, course: c.course, key: c.key, owner: c.role.ID, phase: conquestParty, matching: req.Matching, view: gamewire.ConquestState{Content: req.Content}}
	s.party = slices.Clone(p)
	if rewards == 0 {
		out = append(out, soloNotice(uint16(s.owner), "本期奖励次数已用完，继续挑战仍会消耗入场次数和疲劳。"))
	}
	if c.course.worldBoss != nil {
		// Revalidate town gauge/claims when creating a party after rotation.
		views, e := s.worldBossView(now, c, true)
		if e != nil {
			return nil, e
		}
		out = append(out, views...)
	}
	return append(out, legionMove(c.town, rule.Waiting.Area, rule.Waiting.X, rule.Waiting.Y)...), nil
}

func pickConquestMaze(stage catalog.ConquestStage) (catalog.Dungeon, error) {
	var total uint64
	for _, d := range stage.Mazes {
		total += uint64(max(1, d.MazeWeight))
	}
	if total == 0 {
		return catalog.Dungeon{}, fmt.Errorf("no maze for %d", stage.DungeonID)
	}
	n := rand.Uint64N(total)
	for _, d := range stage.Mazes {
		weight := uint64(max(1, d.MazeWeight))
		if n < weight && d.ID == stage.DungeonID && len(d.Rooms) > 0 {
			return d, nil
		}
		if n < weight {
			break
		}
		n -= weight
	}
	return catalog.Dungeon{}, fmt.Errorf("invalid maze for %d", stage.DungeonID)
}

func (s *conquestSession) begin(now time.Time, c conquestClient, req gamewire.ConquestCommand) ([]gamewire.RaidPacket, error) {
	r := s.course.rule
	if req.Content != r.Content || c.town.Position.Area != r.Waiting.Area {
		return nil, entryDenied("请在征讨准备区开始当前副本。")
	}
	ack := gamewire.ConquestStartResponse(0)
	switch s.phase {
	case conquestCountdown, conquestPlaying:
		return s.withBoard(now, ack)
	case conquestRetreated:
		if !s.paid || !now.Before(s.deadline) {
			return nil, entryDenied("本次征讨已结束。")
		}
		if err := c.eligible(now); err != nil {
			return nil, err
		}
		out, e := s.enter(now, c, s.stage)
		if e != nil {
			return nil, e
		}
		return append([]gamewire.RaidPacket{ack}, out...), nil
	case conquestParty:
	default:
		return nil, entryDenied("请先退出上一次征讨。")
	}
	if err := c.eligible(now); err != nil {
		return nil, err
	}
	rotation := r.RotationIndex(now)
	route := r.RouteAt(rotation)
	if c.course.worldBoss != nil {
		reqParty, e := gamewire.DecodeConquestParty(s.party)
		if e != nil {
			return nil, e
		}
		rot := c.course.worldBoss.ActiveRotation(now)
		id := rot.Normal
		if s.worldBossMode == 1 {
			id = rot.Challenge
		}
		if reqParty.Selection != 0 {
			if _, _, _, ok := c.course.worldBoss.Dungeon(reqParty.Selection); !ok {
				return nil, fmt.Errorf("invalid world boss dungeon selection")
			}
			id = reqParty.Selection
		}
		route = nil
		for _, stage := range r.Stages {
			if stage.DungeonID == id {
				route = []catalog.ConquestStage{stage}
				break
			}
		}
	}
	if len(route) == 0 {
		return nil, fmt.Errorf("no active conquest route")
	}
	mazes := make([]catalog.Dungeon, len(route))
	for i, x := range route {
		d, err := pickConquestMaze(x)
		if err != nil {
			return nil, err
		}
		mazes[i] = d
	}
	if err := func() error {
		if c.course.worldBoss != nil {
			return nil
		}
		return c.town.Store.CheckConquestEntry(context.Background(), s.owner, conquestAdmission(r, mazes[0], c.names), now)
	}(); err != nil {
		return nil, err
	}
	s.view = gamewire.ConquestState{Content: r.Content, Rotation: uint32(rotation), RemainingCoins: uint32(r.CoinLimit), Dungeon: mazes[0].ID, KeyGauge: 1, HiddenNamedAlive: r.HiddenNamed != 0}
	s.route, s.mazes = route, mazes
	s.run = fmt.Sprintf("conquest-%d-%d-%d", s.owner, r.Content, now.UnixNano())
	s.phase, s.nextAt = conquestCountdown, now.Add(time.Duration(r.StartSeconds)*time.Second)
	s.setupBoard()
	if c.course.worldBoss != nil {
		// The chosen authored route may differ from the login or party-day
		// rotation. Publish its actual mode/gauge before the countdown.
		views, e := s.worldBossView(now, c, true)
		if e != nil {
			return nil, e
		}
		return s.withBoard(now, append([]gamewire.RaidPacket{ack}, views...)...)
	}
	return s.withBoard(now, ack)
}

func (s *conquestSession) enter(now time.Time, c conquestClient, stage int) ([]gamewire.RaidPacket, error) {
	if stage < 0 || stage >= len(s.mazes) || s.run == "" {
		return nil, fmt.Errorf("invalid conquest stage %d", stage)
	}
	r, d := s.course.rule, s.mazes[stage]
	if r.Content == 35 && s.view.SavePoint > 0 && int(s.view.SavePoint) < len(r.SavePoints) {
		d.Start = r.SavePoints[s.view.SavePoint]
	}
	m := raidSession{roster: gamewire.RaidRoster{Actor: uint16(s.owner)}}
	scene, packets, err := m.scene(d, c.town.Position)
	if err != nil {
		return nil, err
	}
	// Nightmare challenge uses the native special-dungeon entry mode, not
	// the ordinary scene's zero mode. The old self-repair profile sets
	// N27[0]=1, and the current reader 145512c20 selects mode 3 from it.
	// Keep the current 45-byte envelope and other content untouched.
	if c.course.worldBoss != nil {
		if err = worldBossSceneEntry567(packets, c.course.worldBoss, d.ID); err != nil {
			return nil, err
		}
	}
	if c.course.nightmareNative && r.Content == 32 {
		if err = nightmareSceneEntry567(packets, d.ID); err != nil {
			return nil, err
		}
	}
	var out []gamewire.RaidPacket
	if !s.paid {
		if err = c.eligible(now); err != nil {
			return nil, err
		}
		var receipt characters.DungeonEntryReceipt
		if c.course.worldBoss != nil {
			s.worldBossRun, err = c.town.Store.BeginWorldBoss(context.Background(), c.course.worldBoss, s.run, d.ID, []characters.WorldBossAdmissionMember{{Role: s.owner, Connection: c.connection, Fame: c.role.Fame}}, now.Add(-time.Duration(r.StartSeconds)*time.Second))
			receipt.Used, receipt.Limit = c.role.FatigueUsed, c.role.Fatigue
		} else {
			receipt, err = c.town.Store.ChargeConquestEntry(context.Background(), s.owner, s.run, conquestAdmission(r, d, c.names), now)
		}
		if err != nil {
			return nil, err
		}
		s.paid = true
		s.start, s.deadline = now, now.Add(time.Duration(r.TimeLimitSeconds)*time.Second)
		if c.course.worldBoss != nil {
			s.start, s.deadline = s.worldBossRun.Ready, s.worldBossRun.Deadline
		}
		for _, item := range receipt.Items {
			row := gamewire.StoredItemRecord(item)
			if item.Quantity == 0 {
				row = gamewire.EmptyItemRecord(item.Slot)
			}
			out = append(out, gamewire.RaidPacket{ID: 14, Body: gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)})
		}
		c.role.FatigueUsed, c.role.Fatigue = receipt.Used, receipt.Limit
		c.town.Role.FatigueUsed, c.town.Role.Fatigue = receipt.Used, receipt.Limit
		out = append(out, gamewire.RaidPacket{ID: 36, Body: gamewire.FatigueState(receipt.Used, receipt.Limit)})
	}
	if s.scene != nil {
		s.view.CoinsUsed = s.coinsBefore + uint32(s.scene.RaidCoinsUsed())
	}
	s.phase, s.stage, s.scene = conquestPlaying, stage, scene
	s.view.Floor, s.view.Dungeon = uint32(stage), d.ID
	s.extra = conquestEvents{}
	s.nextAt, s.stageDeadline = time.Time{}, time.Time{}
	s.encounter++
	s.stageRules(now)
	s.coinsBefore = s.view.CoinsUsed
	scene.Store = c.town.Store
	if r.Content == 32 {
		if s.nightmareAttempt == 0 {
			s.nightmareAttempt, err = c.town.Store.BeginNightmareAttempt(context.Background(), s.owner, s.run, d.ID, s.start)
			if err != nil {
				return nil, err
			}
		}
		scene.NightmareRecovery = &characters.NightmareRecoveryUse{Run: s.run, Attempt: s.nightmareAttempt}
	}
	if c.course.worldBoss != nil {
		scene.SetWorldBossLife(fmt.Sprintf("%s-%d", s.run, s.encounter), max(0, s.coinLimit()-int(s.coinsBefore)))
	} else {
		scene.SetLegionLife(fmt.Sprintf("%s-%d", s.run, s.encounter), max(0, s.coinLimit()-int(s.coinsBefore)), false)
	}
	scene.RaidExitAllowed = s.allowMove
	if c.course.nightmareNative && r.Content == 32 {
		ids := []uint32{r.CounterDungeon}
		for _, stage := range r.Stages {
			ids = append(ids, stage.DungeonID)
		}
		fame := r.Fame
		if c.course.nightmareDynamicFame != nil {
			snapshot, e := c.course.nightmareDynamicFame.resolve(now)
			if e != nil {
				return nil, e
			}
			fame = snapshot.Fame
		}
		body, e := gamewire.NightmareRequiredFame(fame, ids)
		if e != nil {
			return nil, e
		}
		out = append(out, gamewire.RaidPacket{ID: 2399, Body: body})
	}
	if c.course.worldBoss != nil {
		// Old self-repair ProjectInfo sends a gauge for the actual run
		// rotation, not the preceding town's snapshot. Emit it before
		// entering the new client scene so combat starts with its own data.
		views, e := s.worldBossView(now, c, false)
		if e != nil {
			return nil, e
		}
		out = append(out, views...)
	}
	state, err := s.board(now)
	if err != nil {
		return nil, err
	}
	out = append(out, state...)
	return append(out, packets...), nil
}

func (s *conquestSession) retreat(now time.Time, c conquestClient, cmd uint16) ([]gamewire.RaidPacket, error) {
	if c.course.worldBoss != nil {
		return s.endWorldBossContribution(now, c, cmd)
	}
	if !s.paid || s.phase != conquestPlaying || s.scene == nil {
		return nil, entryDenied("当前无法撤退。")
	}
	s.view.CoinsUsed = s.coinsBefore + uint32(s.scene.RaidCoinsUsed())
	out := exitSolo(s.scene, c.town, cmd == 42)
	if cmd == 72 {
		out = append([]gamewire.RaidPacket{gamewire.MichaelaRetreatAck()}, out...)
	}
	s.scene, s.phase = nil, conquestRetreated
	s.stageDeadline = time.Time{}
	if s.view.Content == 37 {
		s.stage = 0
		s.rollTrial()
	}
	out = append(out, soloNotice(uint16(s.owner), "已撤退，重新开始可继续本次征讨，不会重复扣除入场费用。"))
	return s.withBoard(now, out...)
}

func (s *conquestSession) leave(c conquestClient, cmd uint16) []gamewire.RaidPacket {
	var out []gamewire.RaidPacket
	if cmd == 1736 {
		out = append(out, gamewire.ConquestCommandResponse(cmd, gamewire.ConquestCommand{}, 0))
	}
	if cmd == 72 {
		out = append(out, gamewire.MichaelaRetreatAck())
	}
	r := s.course.rule.Recruiting
	c.town.Position = characters.Position{Town: r.Town, Area: r.Area, X: r.X, Y: r.Y}
	if s.course.nightmareNative && s.course.rule.Content == 32 && s.paid && s.scene != nil && s.owner == c.town.Role.ID {
		c.town.ArmNightmareArrival567(s.owner)
	}
	if s.paid {
		s.view.Phase = 14
		if s.phase != conquestRewarded {
			s.view.Outcome = 2
		}
		state, _ := s.view.Packets()
		out = append(out, state...)
	}
	out = append(out, exitSolo(s.scene, c.town, cmd == 42)...)
	out = append(out, gamewire.ConquestLeavePackets(s.key)...)
	*s = conquestSession{}
	return out
}
