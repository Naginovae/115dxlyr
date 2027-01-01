package main

import (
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

// All callbacks run on the owning channel loop. camp keeps the paid run
// between encounters, whereas exit releases both the scene and the run.
type legionOps struct {
	gate   func() bool
	used   func(catalog.LegionSolo) (uint16, error)
	result func() []characters.MailAttachment
	enter  func(rule catalog.LegionSolo, d catalog.Dungeon, first bool) ([]gamewire.RaidPacket, error)
	settle func(rule catalog.LegionSolo) (bool, error)
	camp   func() []gamewire.RaidPacket
	exit   func() []gamewire.RaidPacket
}

type legionStep byte

const (
	legionLobby legionStep = iota
	legionCountdown
	legionWaiting
	legionSelecting
	legionReady
	legionFighting
	legionCleared
	legionMovie
	legionResult
)

type legionSession struct {
	server, channel    byte
	key                uint32
	content            uint16
	extraHPPercent     uint16
	step               legionStep
	readyAt, enteredAt time.Time
	paid, inScene      bool
	retryPending       bool
	last               int32
	view               gamewire.LegionState
	awards             []catalog.RaidReward
	previousClear      time.Duration
}

func (l *legionSession) handles(id uint16) bool {
	switch id {
	case 12, 2043, 2044, 2045, 2046, 2047, 2080, 2143, 2227, 2291, 2292, 2294, 2355, 2356:
		return true
	case 13:
		return l.key != 0
	case 42, 72:
		return l.inScene || l.retryPending
	case 2062:
		return l.inScene || l.awaitingApocalypseGate() || l.paid && l.step == legionReady && l.view.Phase > 0
	case 2059, 1646:
		return l.inScene
	}
	return false
}

func (l *legionSession) handle(now time.Time, all map[uint16]catalog.LegionSolo, role characters.Role, town *world.Session, id uint16, p []byte, ops legionOps) ([]gamewire.RaidPacket, error) {
	if town == nil || !town.Transient || role.ID < 1 || role.ID >= 65535 || town.Role.ID != role.ID {
		return nil, entryDenied("请在对应的军团频道操作。")
	}
	actor := uint16(role.ID)
	key := gamewire.RaidKey(actor, l.server, l.channel)
	if l.key != 0 && key != l.key {
		return nil, entryDenied("军团队伍已失效，请重新创建。")
	}
	if id == 12 {
		req, err := gamewire.DecodeLegionParty(p)
		if err != nil {
			return nil, err
		}
		rule, ok := all[req.Content]
		if !ok || rule.Town != town.Position.Town || rule.Content != req.Content || len(rule.Maps) == 0 {
			return nil, entryDenied("该军团与当前频道不符，或缺少关卡数据。")
		}
		if l.step != legionLobby || (l.key != 0 && req.Content != l.content) {
			return nil, entryDenied("请先退出当前军团队伍。")
		}
		var used uint16
		if ops.used != nil {
			used, err = ops.used(rule)
			if err != nil {
				return nil, err
			}
		}
		out, err := gamewire.LegionPartyPacketsWithCounters(key, actor, p, min(used, rule.EntryLimit), rule.EntryLimit)
		if err != nil {
			return nil, err
		}
		l.key, l.content = key, req.Content
		l.extraHPPercent = req.ExtraHPPercent
		return append(out, legionMove(town, rule.Area, rule.WaitX, rule.WaitY)...), nil
	}
	rule, ok := all[l.content]
	if !ok || l.key == 0 || rule.Content != l.content || town.Position.Town != rule.Town {
		return nil, entryDenied("请在对应的军团频道创建队伍。")
	}
	if l.content >= 106 && l.step >= legionReady {
		rule, ok = rule.WithDifficulty(l.view.Choice)
		if !ok {
			return nil, entryDenied("该军团难度缺少入场或奖励数据。")
		}
	}
	// The timer and C39 are internal events. A raw monster death must pass
	// the active scene's actor, membership and boss checks before reaching here.
	switch id {
	case 0:
		if l.readyAt.IsZero() || now.Before(l.readyAt) {
			return nil, nil
		}
		l.readyAt = time.Time{}
		switch l.step {
		case legionCountdown:
			return l.prepare(rule)
		case legionSelecting:
			req := gamewire.LegionCommand{First: 2, Flag: 1, Content: uint32(l.content)}
			if len(l.view.Offers) > 0 {
				req.Second = int32(l.view.Offers[0].ID)
			}
			return l.selectCard(now, rule, role.Fame, gamewire.LegionSelectionOpcode(l.content), req)
		case legionCleared:
			if l.view.Phase == l.last {
				return l.showResult()
			}
			if l.awaitingApocalypseGate() {
				// A genuine shortcut choice belongs to the player; never auto-pick.
				return nil, nil
			}
			return l.advance(rule, ops)
		case legionReady:
			if l.inScene && l.view.Phase > 0 && l.content >= 104 && l.content != 106 && !(l.content == 107 && l.view.Phase == 1) {
				return l.enter(now, rule, ops, false)
			}
		case legionMovie:
			return l.showResult()
		case legionFighting:
			if l.content == 107 && l.view.Phase == 1 && apocalypseRouteSupported567(rule) {
				apocalypseLatchClosed567(&l.view, now.Sub(l.enteredAt))
			}
			return l.returnToCamp(rule, ops, gamewire.RaidPacket{})
		}
		return nil, nil
	case 39:
		// Apocalypse's first "hunt boss" is a role selector. A scripted
		// despawn cannot choose a role on behalf of this character.
		if l.content == 107 && l.view.Phase == 0 && l.view.Role == 0 {
			return nil, nil
		}
		return l.clear(now, rule, ops)
	case 13:
		if len(p) != 0 && len(p) != 8 {
			return nil, fmt.Errorf("invalid legion leave extent")
		}
		out := l.stop(ops)
		out = append(out, gamewire.LegionLeavePackets(key, l.content)...)
		l.key, l.content = 0, 0
		l.extraHPPercent = 0
		return append(out, legionMove(town, rule.CampArea, rule.CampX, rule.CampY)...), nil
	case 42, 72:
		return l.retreat(now, id, p, rule, ops)
	case 1646:
		if l.step == legionMovie && len(p) == 8 && p[0] == 1 {
			return l.showResult()
		}
		return nil, nil
	}
	req, err := gamewire.DecodeLegionCommand(id, p)
	if err != nil {
		return nil, err
	}
	if (id == 2043 || id == 2045 || id == 2046) && req.First != int32(l.content) {
		return nil, entryDenied("军团类型与已建队伍不一致。")
	}
	switch id {
	case 2043:
		if l.step == legionLobby && ops.used != nil {
			used, err := ops.used(rule)
			if err != nil {
				return nil, err
			}
			if used >= rule.EntryLimit {
				return nil, entryDenied(fmt.Sprintf("本周军团入场次数已用完（%d/%d）。", used, rule.EntryLimit))
			}
		}
		if uint32(role.Level) < rule.Level || role.Fame < rule.Fame {
			return nil, entryDenied(fmt.Sprintf("该军团需要 %d 级、名望 %d。当前 %d 级、名望 %d。", rule.Level, rule.Fame, role.Level, role.Fame))
		}
		return l.start(now, rule)
	case 2044:
		return append([]gamewire.RaidPacket{gamewire.LegionAbandonResponse()}, l.stop(ops)...), nil
	}
	if l.step <= legionCountdown {
		return nil, entryDenied("请先开始军团战并等待倒计时结束。")
	}
	switch id {
	case 2045:
		if l.awaitingApocalypseGate() && req.Second > l.view.Phase && req.Second <= l.last {
			return l.crossApocalypseGate(now, rule, ops, req.Second, true)
		}
		if l.content == 107 && l.view.Phase == 1 && l.step == legionReady && l.inScene {
			return nil, entryDenied("请从导航室的真实出口进入首领房。")
		}
		if req.Second != l.view.Phase {
			return nil, entryDenied("请选择当前军团关卡。")
		}
		return l.enter(now, rule, ops, true)
	case 2046:
		return l.reward(now, rule, req)
	case 2059:
		if l.inScene && req.First <= 1000 && req.Second <= 1000 {
			return []gamewire.RaidPacket{gamewire.LegionPhaseAccepted()}, nil
		}
	case 2062:
		next := l.view.Phase
		gate := l.awaitingApocalypseGate()
		if gate {
			// The C2062 target is the selected physical gate, not the next index.
			next = -1
			for i, stage := range l.view.Stages {
				if stage.Dungeon == uint32(req.First) {
					next = int32(i)
					break
				}
			}
		}
		if l.content < 104 || next <= 0 || next > l.last || int(next) >= len(l.view.Stages) || (!l.inScene && l.step != legionReady && !gate) || !l.paid ||
			req.Flag != 0 || req.First <= 0 || uint32(req.First) != l.view.Stages[next].Dungeon {
			return nil, entryDenied("请选择已解锁的下一关。")
		}
		ack := gamewire.RaidPacket{Kind: 1, ID: 2062, Body: []byte{1}}
		if l.step == legionFighting {
			return []gamewire.RaidPacket{ack}, nil
		}
		var out []gamewire.RaidPacket
		if gate {
			out, err = l.crossApocalypseGate(now, rule, ops, next, true)
		} else {
			out, err = l.enter(now, rule, ops, true)
		}
		if err != nil {
			return nil, err
		}
		return append(out, ack), nil
	case 2356:
		// Same-duty repeat while still in the loaded navigation room is an
		// idempotent selection, not a stage clear.
		if l.content == 107 && req.Content == 107 && l.paid && l.inScene && l.view.Phase == 0 && l.step == legionFighting && l.view.Role != 0 && uint32(req.First) == l.view.Role && ops.gate != nil && ops.gate() {
			state, err := l.view.Packet()
			if err != nil {
				return nil, err
			}
			return []gamewire.RaidPacket{state, gamewire.LegionRoleResponse()}, nil
		}
		// Native client may also replay after the genuine prologue clear.
		if l.content == 107 && req.Content == 107 && l.paid && l.view.Phase == 1 && l.view.PhaseMarks[0] == 1 && l.view.Role != 0 && uint32(req.First) == l.view.Role && (l.step == legionReady || l.step == legionFighting) {
			return []gamewire.RaidPacket{gamewire.LegionRoleResponse()}, nil
		}
		if l.content == 107 && req.Content == 107 && req.First >= 1 && req.First <= 2 && l.step == legionFighting && l.view.Phase == 0 && l.view.Role == 0 {
			if ops.gate == nil || !ops.gate() {
				return nil, entryDenied("请在末世录导航室加载完成后选择职责。")
			}
			l.view.Role = uint32(req.First)
			state, err := l.view.Packet()
			if err != nil {
				return nil, err
			}
			// Old native HandleModernRole publishes the selected role in
			// phase0, then ACK. The roleselect actor subsequently reports
			// its own C39, and the player uses the navigation-room exit.
			return []gamewire.RaidPacket{state, gamewire.LegionRoleResponse()}, nil
		}
	case 2292:
		if l.content == 106 && l.step == legionFighting && req.Flag < 7 && req.First > 0 && rule.RelicSource[req.Flag] == uint32(req.First) {
			d := rule.Maps[l.view.Stages[l.view.Phase].Index]
			for _, room := range d.Rooms {
				for _, mon := range room.Monsters {
					if mon.Template == uint32(req.First) && l.view.RelicMask&(1<<req.Flag) == 0 {
						l.view.RelicMask |= 1 << req.Flag
						state, e := l.view.Packet()
						if e != nil {
							return nil, e
						}
						return []gamewire.RaidPacket{state, gamewire.LegionRelicResponse(req)}, nil
					}
				}
			}
		}
	case 2294:
		if l.content == 106 && l.view.Phase == l.last && l.step >= legionCleared {
			return []gamewire.RaidPacket{gamewire.LegionVenusEndResponse()}, nil
		}
		if expert, ok := rule.WithDifficulty(1); ok && l.venusExpertExit(expert) {
			out, err := l.settle(expert, ops, l.previousClear, true)
			if err != nil {
				return nil, err
			}
			l.view.Stages[3].Status = 2
			l.view.VenusEarlyEnd = true
			l.view.Choice, l.view.Phase, l.last = 1, 2, 2
			l.step, l.view.Status, l.view.Outcome = legionCleared, 2, 3
			l.readyAt = now.Add(5 * time.Second)
			state, err := l.sendState(out...)
			if err != nil {
				return nil, err
			}
			return append(state, gamewire.LegionVenusEndResponse()), nil
		}
	default:
		if id == gamewire.LegionSelectionOpcode(l.content) && (id != 2355 || req.Content == 107) {
			return l.selectCard(now, rule, role.Fame, id, req)
		}
	}
	return nil, entryDenied("该操作与当前军团或关卡不符。")
}

func legionMove(town *world.Session, area uint32, x, y uint16) []gamewire.RaidPacket {
	if area == 0 || town.Position.Area == area {
		return nil
	}
	town.Position.Area, town.Position.X, town.Position.Y = area, x, y
	actor := uint16(town.Role.ID)
	return []gamewire.RaidPacket{
		{ID: 23, Body: gamewire.UserArea(actor, town.Position.Town, area, x, y)},
		{ID: 24, Body: gamewire.AreaUsers(actor, town.Position.Town, area, x, y)},
	}
}

func (l *legionSession) sendState(pre ...gamewire.RaidPacket) ([]gamewire.RaidPacket, error) {
	state, err := l.view.Packet()
	if err != nil {
		return nil, err
	}
	return append(pre, state), nil
}

func (l *legionSession) start(now time.Time, rule catalog.LegionSolo) ([]gamewire.RaidPacket, error) {
	ack := gamewire.LegionStartResponse(0)
	if l.step != legionLobby {
		return l.sendState(ack)
	}
	order := rule.Order(now)
	if rule.Content == 101 {
		rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	}
	view := gamewire.LegionState{Content: l.content, Choice: 255, Phase: -1, Status: 1, Submode: 1}
	for i, index := range order {
		if int(index) >= len(rule.Maps) || rule.Maps[index].ID == 0 || slices.Contains(order[:i], index) {
			return nil, entryDenied("当前军团的关卡顺序没有可用地图。")
		}
		view.Stages = append(view.Stages, gamewire.LegionStage{Index: index, Status: 2, Dungeon: rule.Maps[index].ID})
	}
	last := int32(len(order) - 1)
	if l.content >= 106 {
		last = legionLastPhase(l.content, 0)
	}
	if last < 0 || int(last) >= len(order) || len(order) > 6 {
		return nil, entryDenied("军团关卡数据不完整。")
	}
	l.last, l.step, l.view, l.readyAt = last, legionCountdown, view, now.Add(3*time.Second)
	return l.sendState(ack)
}

func legionDraw(rule catalog.LegionSolo, phase int32) ([]gamewire.LegionOffer, error) {
	if rule.Content >= 105 {
		return nil, nil
	}
	pools := []int16{0, 1, 2}
	switch {
	case rule.Content == 102 && phase == 2:
		pools = append(pools, 3)
	case rule.Content == 103:
		pools = append(pools, 4+int16(phase))
	}
	var offers []gamewire.LegionOffer
	for _, pool := range pools {
		total := 0
		for _, card := range rule.Missions {
			if card.Pool == pool && card.Weight > 0 {
				total += card.Weight
			}
		}
		if total <= 0 {
			return nil, entryDenied("缺少当前关卡的任务卡数据。")
		}
		roll := rand.IntN(total)
		for _, card := range rule.Missions {
			if card.Pool != pool || card.Weight <= 0 {
				continue
			}
			roll -= card.Weight
			if roll >= 0 {
				continue
			}
			grade := pool + 1
			if pool >= 4 {
				grade = 3
				if phase == 2 {
					grade = 4
				}
			}
			value, step := int(card.Value), max(int(card.Step), 1)
			if card.Max > card.Value {
				value += step * rand.IntN(1+(int(card.Max)-value)/step)
			}
			offers = append(offers, gamewire.LegionOffer{ID: card.ID, Fixed: card.Fixed, Value: int16(value), Grade: grade})
			break
		}
	}
	return offers, nil
}

func (l *legionSession) prepare(rule catalog.LegionSolo) ([]gamewire.RaidPacket, error) {
	return l.prepareAt(rule, l.view.Phase+1)
}

func (l *legionSession) prepareAt(rule catalog.LegionSolo, phase int32) ([]gamewire.RaidPacket, error) {
	offers, err := legionDraw(rule, phase)
	if err != nil {
		return nil, err
	}
	l.view.Phase, l.view.Outcome, l.view.Offers = phase, 0, offers
	l.view.Stages[phase].Status = 0
	l.view.Reselections, l.view.Retries = 0, 0
	l.step, l.view.Status = legionReady, 2
	if len(offers) > 0 || phase == 0 && l.content >= 106 {
		l.step, l.view.Status, l.view.Choice = legionWaiting, 6, 255
	} else if l.content == 105 {
		l.view.Choice = 0
	}
	return l.sendState()
}

// Both clients list the full stage table, even when the selected operation
// terminates early. Keep the table intact so that the script indices match.
func legionLastPhase(content uint16, difficulty byte) int32 {
	switch content {
	case 106:
		if difficulty == 2 {
			return 3
		}
		return 2
	case 107:
		if difficulty > 0 {
			return 5
		}
		return 3
	}
	return -1
}

func (l *legionSession) selectCard(now time.Time, rule catalog.LegionSolo, fame uint32, id uint16, req gamewire.LegionCommand) ([]gamewire.RaidPacket, error) {
	if l.step < legionWaiting || l.step > legionReady || l.content >= 106 && l.view.Phase != 0 {
		return nil, entryDenied("当前阶段不能选择作战任务。")
	}
	// Only an explicit Venus reselection before the first clear may
	// reopen a paid difficulty. A delayed prompt must not erase Choice.
	if l.paid && l.content >= 106 && !(l.content == 106 && l.retryPending &&
		(req.First == 4 || l.step == legionSelecting && req.First == 2)) {
		return nil, entryDenied("当前军团难度已锁定。")
	}
	if id == 2291 && req.First != 2 {
		req.Flag = 1
	}
	switch req.First {
	case 1, 4:
		if req.Second != -1 || l.content == 105 {
			return nil, entryDenied("当前军团没有可选任务卡。")
		}
		if l.step != legionSelecting {
			if l.step == legionReady && req.First == 4 {
				l.view.Reselections++
			}
			l.readyAt = now.Add(time.Duration(rule.SelectionSeconds) * time.Second)
			l.step, l.view.Choice = legionSelecting, 255
			if l.content >= 104 {
				l.view.Status = 2
			}
		}
		state, err := l.view.Packet()
		if err != nil {
			return nil, err
		}
		return []gamewire.RaidPacket{state, gamewire.LegionSelectionResponse(id, req, int32(l.readyAt.Unix()))}, nil
	case 2:
		slot := 0
		if l.content >= 106 {
			if req.Second < 0 || req.Second > 2 {
				return nil, entryDenied("请选择普通、专家或大师难度。")
			}
			difficulty := byte(req.Second)
			selected, ok := rule.WithDifficulty(difficulty)
			last := legionLastPhase(l.content, difficulty)
			if !ok || last < 0 || int(last) >= len(l.view.Stages) {
				return nil, entryDenied("该难度缺少入场、关卡或奖励数据。")
			}
			if fame < selected.Fame {
				return nil, entryDenied(fmt.Sprintf("该难度需要名望 %d，当前名望 %d。", selected.Fame, fame))
			}
			if id == 2291 {
				if req.Flag == 0 || req.Flag != 1 && !slices.Contains(rule.HPMultiples, req.Flag) {
					return nil, entryDenied("请选择有效的维纳斯血量倍率。")
				}
				l.view.Submode = req.Flag
			}
			l.last, slot = last, int(difficulty)
		} else if l.content == 105 {
			if req.Second != 0 {
				return nil, entryDenied("该军团已在创建队伍时选择难度。")
			}
		} else {
			slot = slices.IndexFunc(l.view.Offers, func(c gamewire.LegionOffer) bool { return int32(c.ID) == req.Second })
			if slot < 0 {
				return nil, entryDenied("请选择本阶段已显示的任务卡。")
			}
		}
		if l.content < 106 && l.step == legionReady && l.view.Choice != byte(slot) {
			return nil, entryDenied("请先点击重新选择任务。")
		}
		l.view.Choice, l.view.Status = byte(slot), 2
		l.step, l.readyAt = legionReady, time.Time{}
		// Normal Forest selects a fresh operation in the cleared room.
		// Arm the continuation only after that selection is confirmed.
		if l.content == 104 && l.inScene && l.view.Phase > 0 {
			l.readyAt = now.Add(5 * time.Second)
		}
		if l.content == 103 || l.content == 104 {
			if len(l.view.History) == 0 {
				l.view.History = make([]gamewire.LegionOffer, 3)
			}
			l.view.History[l.view.Phase] = l.view.Offers[slot]
		}
		ack := gamewire.LegionSelectionResponse(id, req, 0)
		if id == 2291 || id == 2355 {
			state, err := l.view.Packet()
			if err != nil {
				return nil, err
			}
			return []gamewire.RaidPacket{state, ack}, nil
		}
		return l.sendState(ack)
	}
	return nil, entryDenied("未知军团任务操作。")
}

func (l *legionSession) enter(now time.Time, rule catalog.LegionSolo, ops legionOps, ack bool) ([]gamewire.RaidPacket, error) {
	response := gamewire.LegionStageResponse(2045, 0, int32(l.content), l.view.Phase, 0)
	if l.step == legionFighting {
		return l.sendState(response) // replay does not install or charge the map twice
	}
	if l.step != legionReady || ops.enter == nil {
		return nil, entryDenied("请先选择当前关卡的作战任务或难度。")
	}
	if l.content == 107 && l.view.Phase > 0 {
		if l.view.Role == 0 || !l.paid {
			return nil, entryDenied("请先在末世录导航室选择职责。")
		}
		if err := apocalypseValidatePath567(l.view); err != nil {
			return nil, err
		}
		if !slices.Contains(apocalypseRouteForView567(l.view), l.view.Phase) {
			return nil, entryDenied("末世录目标未经路线选择。")
		}
		for i := int32(0); i < l.view.Phase; i++ {
			status := apocalypseStageExpected567(l.view, i, false)
			if l.view.Stages[i].Status != status || (l.view.PhaseMarks[i] == 1) != (status == 1) {
				return nil, entryDenied("请先完成末世录前置关卡。")
			}
		}
	}
	stage := l.view.Stages[l.view.Phase]
	if stage.Status != 0 || int(stage.Index) >= len(rule.Maps) || rule.Maps[stage.Index].ID != stage.Dungeon {
		return nil, entryDenied("当前军团关卡已变化，请重新建队。")
	}
	view := l.view
	if l.content == 107 {
		if l.retryPending && view.ReentryGeneration < 65535 {
			view.ReentryGeneration++
		}
		if view.Phase == 1 {
			view.FirstBossEnteredAt = uint32(now.Unix())
			if apocalypseRouteSupported567(rule) {
				apocalypseApplyGateBoard567(&view, 0)
			}
		}
	}
	state, err := view.Packet()
	if err != nil {
		return nil, err
	}
	out, err := ops.enter(rule, rule.Maps[stage.Index], !l.paid)
	if err != nil {
		return nil, err
	}
	// Apocalypse uses the dungeon header for the chosen difficulty.
	// Venus carries its choice exclusively in N2655.
	if l.content == 107 {
		for _, p := range out {
			if p.Kind == 0 && p.ID == 28 && len(p.Body) >= 5 {
				p.Body[4] = rule.Difficulty
			}
		}
	}
	// EnterLegionAsync sends N27, the matching legion view, then N28/29.
	// Replace the generic pre-map N3. The scene's final N3 remains in place.
	for i, packet := range out {
		if packet.ID != 27 || packet.Kind != 0 || len(packet.Body) < 3 {
			continue
		}
		packet.Body[0] = 1
		if l.inScene && int(stage.Index) < len(rule.KeepMasks) && rule.KeepMasks[stage.Index] != 0 {
			packet.Body[1], packet.Body[2] = 1, rule.KeepMasks[stage.Index]
		}
		if i+1 < len(out) && out[i+1].ID == 3 {
			out[i+1] = state
		} else {
			out = slices.Insert(out, i+1, state)
		}
		break
	}
	l.step, l.paid, l.inScene = legionFighting, true, true
	l.enteredAt, l.readyAt = now, time.Time{}
	l.view, l.retryPending = view, false
	if int(stage.Index) < len(rule.Timeouts) && rule.Timeouts[stage.Index] > 0 {
		seconds := rule.Timeouts[stage.Index]
		l.readyAt = now.Add(time.Duration(seconds) * time.Second)
	}
	if ack {
		out = append(out, response)
	}
	return out, nil
}

func (l *legionSession) configureLife(scene *tutorial.Session, rule catalog.LegionSolo, run *soloRun) {
	// Retries have a fresh coin budget, but share the same admission.
	run.stage = int(l.view.Phase)
	run.encounter++
	key := fmt.Sprintf("%s-encounter-%d", run.key, run.encounter)
	stage := l.view.Stages[l.view.Phase].Index
	var mission int16
	if int(l.view.Choice) < len(l.view.Offers) {
		mission = l.view.Offers[l.view.Choice].ID
	}
	scene.SetLegionLife(key, rule.CoinLimit(stage, mission), rule.WaitForPhaseRecovery(stage))
	scene.SetLegionHPMultiplier(l.hpMultiplier())
}

func (l *legionSession) armDefeat(scene *tutorial.Session) bool {
	at := scene.LegionDefeatAt()
	if l.step != legionFighting || !l.inScene || !l.paid || at.IsZero() || (!l.readyAt.IsZero() && !at.Before(l.readyAt)) {
		return false
	}
	l.readyAt = at
	return true
}

// N1474 belongs after the current room's C37. A repeated load keeps the
// original deadline, including the time spent loading the client.
func (l *legionSession) loaded() []gamewire.RaidPacket {
	if l.step != legionFighting || !l.inScene || !l.readyAt.After(l.enteredAt) {
		return nil
	}
	seconds := uint32(l.readyAt.Sub(l.enteredAt) / time.Second)
	return []gamewire.RaidPacket{gamewire.LegionTimer(seconds, l.enteredAt)}
}

func (l *legionSession) clear(now time.Time, rule catalog.LegionSolo, ops legionOps) ([]gamewire.RaidPacket, error) {
	if l.step != legionFighting || !l.inScene || now.Before(l.enteredAt) {
		return nil, nil
	}
	elapsed := now.Sub(l.enteredAt)
	phase := l.view.Phase
	var out []gamewire.RaidPacket
	awards := l.awards
	succeeded := true
	if l.content <= 104 {
		if int(l.view.Choice) >= len(l.view.Offers) {
			return nil, fmt.Errorf("missing active legion operation")
		}
		award, ok, err := rule.MissionAward(l.view.Offers[l.view.Choice].ID, elapsed, rand.Uint64N)
		if err != nil {
			return nil, err
		}
		succeeded = ok
		if ok {
			awards = append(awards, award)
		}
	}
	if phase == l.last {
		rule.OperationAwards = awards
		var err error
		out, err = l.settle(rule, ops, elapsed, succeeded)
		if err != nil {
			return nil, err
		}
	}
	l.previousClear = elapsed
	l.awards = awards
	l.view.Stages[phase].Status = 1
	if l.content == 107 {
		l.view.PhaseMarks[phase] = 1
		l.view.ClearMilliseconds[phase] = uint64(elapsed.Milliseconds())
		if phase == 1 && apocalypseRouteSupported567(rule) {
			apocalypseApplyGateBoard567(&l.view, elapsed)
		}
	}
	l.step, l.view.Status, l.view.Outcome = legionCleared, 2, 3
	// Don't leave a player stranded if the result prompt is dismissed
	// before the client sends its optional reward/return requests.
	l.readyAt = now.Add(5 * time.Second)
	out, err := l.sendState(out...)
	if err != nil {
		return nil, err
	}
	if phase < l.last && l.content >= 104 {
		if l.awaitingApocalypseGate() {
			// Project the first boss clear, then the gate board for that
			// same phase. C2062 or the existing solo timer commits the move.
			l.view.Outcome = 0
			l.readyAt = time.Time{}
			return l.sendState(out...)
		}
		next, err := l.advance(rule, ops)
		if err != nil {
			return nil, err
		}
		// Venus sends C2062 after its local transition (around 20s).
		// Starting the fight early consumes the clock during the cutscene.
		if l.step == legionReady && l.content != 106 && !(l.content == 107 && phase == 0) {
			l.readyAt = now.Add(5 * time.Second)
		}
		return append(out, next...), nil
	}
	return out, nil
}

func (l *legionSession) awaitingApocalypseGate() bool {
	return l.content == 107 && l.step == legionCleared && l.view.Phase == 1 &&
		(l.view.Choice == 1 || l.view.Choice == 2)
}

func (l *legionSession) crossApocalypseGate(now time.Time, rule catalog.LegionSolo, ops legionOps, target int32, ack bool) ([]gamewire.RaidPacket, error) {
	if !l.awaitingApocalypseGate() || !l.paid || len(l.view.Stages) != 6 || l.last != 5 || !apocalypseRouteSupported567(rule) ||
		l.view.Role == 0 || l.view.PhaseMarks[0] != 1 || l.view.PhaseMarks[1] != 1 || l.view.Stages[1].Status != 1 {
		return nil, entryDenied("请先通关末世录首个战斗区域。")
	}
	board := apocalypseBoardForState567(l.view, time.Duration(l.view.ClearMilliseconds[1])*time.Millisecond)
	var flow byte
	for _, f := range board {
		path := apocalypseFlow567(l.view.Choice, f)
		if len(path) > 0 && path[0] == target {
			flow = f
			break
		}
	}
	if flow == 0 {
		return nil, entryDenied("该末世录传送门未开启或已封闭。")
	}
	before := *l
	before.view.Stages = slices.Clone(l.view.Stages)
	l.view.ApocalypseFlow = flow
	l.readyAt = time.Time{}
	if _, err := l.prepareAt(rule, target); err != nil {
		*l = before
		return nil, err
	}
	out, err := l.enter(now, rule, ops, ack)
	if err != nil {
		*l = before
		return nil, err
	}
	return out, nil
}

func (l *legionSession) settle(rule catalog.LegionSolo, ops legionOps, elapsed time.Duration, succeeded bool) ([]gamewire.RaidPacket, error) {
	if ops.settle == nil {
		return nil, fmt.Errorf("missing legion settlement")
	}
	rewards, err := gamewire.LegionRewardPackets(rule.Reward, rule.Quantity, elapsed, succeeded)
	if err != nil {
		return nil, err
	}
	earned, err := ops.settle(rule)
	if err != nil {
		return nil, err
	}
	if !earned {
		rewards, _ = gamewire.LegionRewardPackets(0, 0, elapsed, false)
	} else if ops.result != nil {
		items := ops.result()
		if len(items) > 0 {
			rows := make([]gamewire.LegionReward, 0, len(items))
			for _, item := range items {
				rows = append(rows, gamewire.LegionReward{Item: item.Template, Quantity: item.Count})
			}
			rewards, err = gamewire.LegionRewardRows(rows, elapsed, succeeded)
			if err != nil {
				return nil, err
			}
		}
	}
	return append(rewards, soloFinished(uint16(l.key), earned)), nil
}

// C2294 ends the optional fourth Venus fight at expert rewards. Require
// the three confirmed kills in this paid attempt, including while the
// client is still transitioning out of the third room.
func (l *legionSession) venusExpertExit(rule catalog.LegionSolo) bool {
	if l.content != 106 || rule.Content != 106 || rule.Difficulty != 1 || !l.paid || !l.inScene ||
		l.view.Choice != 2 || l.view.Phase != 3 || l.last != 3 || len(l.view.Stages) != 4 ||
		(l.step != legionReady && l.step != legionFighting) {
		return false
	}
	for _, stage := range l.view.Stages[:3] {
		if stage.Status != 1 {
			return false
		}
	}
	return l.view.Stages[3].Status == 0
}

func (l *legionSession) advance(rule catalog.LegionSolo, ops legionOps) ([]gamewire.RaidPacket, error) {
	if l.step != legionCleared || l.view.Phase >= l.last {
		return nil, entryDenied("请先完成当前军团关卡。")
	}
	l.readyAt = time.Time{}
	next := l.view.Phase + 1
	if l.content == 107 && l.view.ApocalypseFlow != 0 {
		path := apocalypseRouteForView567(l.view)
		at := slices.Index(path, l.view.Phase)
		if at < 0 || at+1 >= len(path) {
			return nil, fmt.Errorf("invalid Apocalypse route advance")
		}
		next = path[at+1]
	}
	state, err := l.prepareAt(rule, next)
	if err != nil {
		return nil, err
	}
	if l.content <= 103 && l.inScene {
		l.inScene = false
		return append(ops.camp(), state...), nil
	}
	return state, nil
}

func (l *legionSession) reward(now time.Time, rule catalog.LegionSolo, req gamewire.LegionCommand) ([]gamewire.RaidPacket, error) {
	if req.Second < 0 || req.Second > l.view.Phase {
		return nil, entryDenied("当前关卡尚未通关。")
	}
	stage := l.view.Stages[req.Second]
	if req.Flag != stage.Index || stage.Status != 1 {
		return nil, entryDenied("结算请求与已完成关卡不一致。")
	}
	ack := gamewire.LegionStageResponse(2046, 0, req.First, req.Second, req.Flag)
	if l.view.Phase == req.Second && l.step == legionCleared && req.Second == l.last {
		l.step, l.view.Status, l.view.Outcome = legionMovie, 3, 1
		l.readyAt = now.Add(time.Duration(max(1, rule.MovieSeconds)) * time.Second)
		state, err := l.view.Packet()
		if err != nil {
			return nil, err
		}
		return []gamewire.RaidPacket{state, ack}, nil
	}
	return []gamewire.RaidPacket{ack}, nil
}

func (l *legionSession) showResult() ([]gamewire.RaidPacket, error) {
	l.step, l.view.Status, l.view.Outcome = legionResult, 5, 1
	l.readyAt = time.Time{}
	return l.sendState()
}

func (l *legionSession) retreat(now time.Time, id uint16, p []byte, rule catalog.LegionSolo, ops legionOps) ([]gamewire.RaidPacket, error) {
	if !l.inScene && !l.retryPending {
		return nil, entryDenied("当前不在军团地下城。")
	}
	ack := gamewire.RaidPacket{Kind: 1, ID: id, Body: []byte{1}}
	if id == 72 {
		if len(p) != 16 || (p[0] != 1 && p[0] != 2) || p[2] > 1 || slices.ContainsFunc(p[3:], func(b byte) bool { return b != 0 }) {
			return nil, fmt.Errorf("invalid legion return")
		}
		ack.Body = gamewire.OrderNavigation(2)
		ack.Body[1], ack.Body[2] = p[0], p[1]
		if p[0] == 2 || p[1] == 3 {
			return []gamewire.RaidPacket{ack}, nil
		}
		if p[1] != 2 {
			return nil, entryDenied("请选择返回城镇。")
		}
	} else if len(p) != 0 {
		return nil, fmt.Errorf("invalid legion exit")
	}
	if !l.inScene {
		// The client can repeat a withdrawal while the camp is loading.
		return []gamewire.RaidPacket{ack}, nil
	}
	if l.awaitingApocalypseGate() {
		if ops.camp == nil {
			return nil, fmt.Errorf("missing Apocalypse gate camp")
		}
		l.inScene = false
		l.readyAt = time.Time{}
		out := append([]gamewire.RaidPacket{ack}, ops.camp()...)
		return l.sendState(out...)
	}
	if l.content == 107 && l.view.Phase == 1 && l.step == legionFighting && apocalypseRouteSupported567(rule) {
		apocalypseLatchClosed567(&l.view, now.Sub(l.enteredAt))
	}
	if l.step == legionCleared && l.view.Phase < l.last {
		next, err := l.advance(rule, ops)
		if err != nil {
			return nil, err
		}
		if !l.inScene {
			return append([]gamewire.RaidPacket{ack}, next...), nil
		}
	}
	if l.step <= legionFighting {
		return l.returnToCamp(rule, ops, ack)
	}
	var out []gamewire.RaidPacket
	if l.step == legionMovie || l.step == legionCleared && l.view.Phase == l.last {
		result, err := l.showResult()
		if err != nil {
			return nil, err
		}
		out = append(out, result...)
	}
	out = append(out, ack)
	return append(out, l.stop(ops)...), nil
}

// A withdrawal ends just the encounter. Keep the paid run, prior clears,
// operation rewards and stage selection until an explicit leave or abandon.
func (l *legionSession) returnToCamp(rule catalog.LegionSolo, ops legionOps, ack gamewire.RaidPacket) ([]gamewire.RaidPacket, error) {
	if !l.inScene || !l.paid || l.view.Phase < 0 || int(l.view.Phase) >= len(l.view.Stages) || l.view.Stages[l.view.Phase].Status != 0 {
		return nil, entryDenied("当前没有可继续挑战的关卡。")
	}
	failed := l.step == legionFighting
	if failed && rule.RetryLimit >= 0 && int32(l.view.Retries) >= rule.RetryLimit {
		var out []gamewire.RaidPacket
		if ack.ID != 0 {
			out = append(out, ack)
		}
		out = append(out, l.stop(ops)...)
		return append(out, soloNotice(uint16(l.key), "本关重试次数已用完，挑战结束。")), nil
	}
	if ops.camp == nil {
		return nil, fmt.Errorf("missing legion camp")
	}
	if failed {
		if l.view.Retries < 65535 {
			l.view.Retries++
		}
		l.step, l.view.Status, l.view.Outcome = legionReady, 2, 0
		l.retryPending = true
	}
	// A return during a transition keeps the newly unlocked stage.
	// An open operation selection still has its own countdown.
	if l.step != legionSelecting {
		l.readyAt = time.Time{}
	}
	l.enteredAt, l.inScene = time.Time{}, false
	state, err := l.view.Packet()
	if err != nil {
		return nil, err
	}
	camp := ops.camp()
	var out []gamewire.RaidPacket
	forest := ack.ID == 72 && (l.content == 104 || l.content == 105)
	if ack.ID == 72 {
		out = append(out, ack)
		if forest {
			out = append(out, state)
		}
	}
	// Navigation returns place the player before the fatigue update.
	// Direct exits acknowledge after that update, before placement.
	var fatigue gamewire.RaidPacket
	for _, packet := range camp {
		if ack.ID == 72 && packet.ID == 36 {
			fatigue = packet
			continue
		}
		out = append(out, packet)
		if ack.ID == 42 && packet.ID == 36 {
			out = append(out, ack)
		}
		if packet.ID == 24 && fatigue.ID != 0 {
			out = append(out, fatigue)
		}
	}
	if !forest {
		out = append(out, state)
	}
	if failed {
		msg := fmt.Sprintf("可重新挑战第 %d 关，继续挑战不再扣除入场次数。", l.view.Phase+1)
		out = append(out, soloNotice(uint16(l.key), msg))
	}
	return out, nil
}

// C13 also disbands the party. A completed run or C2044 leaves it intact.
func (l *legionSession) stop(ops legionOps) []gamewire.RaidPacket {
	var out []gamewire.RaidPacket
	if l.paid {
		out = append(out, ops.exit()...)
	}
	if l.step != legionLobby {
		out = append(out, gamewire.LegionClosedPacket(l.content))
	}
	*l = legionSession{server: l.server, channel: l.channel, key: l.key, content: l.content, extraHPPercent: l.extraHPPercent}
	return out
}
