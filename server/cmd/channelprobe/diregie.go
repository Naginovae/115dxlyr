package main

import (
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// Each run owns its choice of first island. The three manifestations in
// delezieraid.{hard,heroes}.ctp all set the same clear flag (401).
func (m *raidSession) diregiePlan() ([]catalog.Dungeon, error) {
	stages := append([]catalog.Dungeon(nil), m.course...)
	mode := m.roster.Request.Difficulty()
	if mode == "heroes" || mode == "hard" {
		if len(stages) != 5 || stages[0].ID != 100004601 || stages[1].ID != 100004602 || stages[2].ID != 100004603 {
			return nil, entryDenied("狄瑞吉首阶段据点不完整。")
		}
		stages = []catalog.Dungeon{stages[0], stages[3], stages[4]}
	}
	for _, d := range m.course {
		if !d.NoFatigue || !d.NoExperience || d.ID == 400002242 || len(d.Rooms) != 1 || d.Rooms[0].ID == 0 {
			return nil, entryDenied("狄瑞吉战斗地图数据不完整。")
		}
		boss := false
		for _, actor := range d.Rooms[0].Monsters {
			// Only the hard finale actually runs the shared HP puppet.
			if actor.Rank == 3 && actor.Template != 0 && (actor.Template != 109018995 || mode == "hard" && d.ID == 100004683) {
				boss = true
			}
		}
		if !boss {
			return nil, entryDenied("狄瑞吉据点缺少首领，已取消入场。")
		}
	}
	for i, d := range stages {
		if _, targets := gamewire.DiregieStage(m.roster, d.ID, i); len(targets) == 0 {
			return nil, entryDenied("狄瑞吉攻坚地图与难度不匹配。")
		}
	}
	return stages, nil
}

func diregiePrompt(r gamewire.RaidRoster, stage, total int) gamewire.RaidPacket {
	text := "选择当前战斗据点进入。"
	if mode := r.Request.Difficulty(); mode == "hard" || mode == "heroes" {
		text = [...]string{"选择三个分身中的任意一个进入。", "选择中央的狄瑞吉本体进入。", "选择最终战入口进入。"}[stage]
	}
	return soloNotice(r.Actor, fmt.Sprintf("狄瑞吉攻坚战 %d/%d，按 Insert 打开攻坚地图，%s", stage+1, total, text))
}

// Enter only in response to a party travel request. An active fight,
// countdown, return or delayed click must never start a second room.
func (m *raidSession) diregieTravel(now time.Time, s *soloRun, town *world.Session, current *tutorial.Session, id uint16, p []byte) (*tutorial.Session, []gamewire.RaidPacket, error) {
	r := m.roster
	node := gamewire.DiregieNode(id, p)
	if node == 0 || m.rule.Raid != 14 || r.State != 2 || !m.paidSolo(s) || now.Before(s.started) ||
		town == nil || !town.Transient || town.Position.Town != 228 || !m.waitingArea(town.Position.Area) || town.Role.ID != s.owner {
		return nil, nil, entryDenied("请先在狄瑞吉攻坚战等候区开始攻坚。")
	}
	if !m.atCamp || m.location != 0 || current != nil && current.Active || !s.nextAt.IsZero() {
		return nil, nil, entryDenied("请先完成当前战斗或撤退。")
	}
	d := s.stages[s.stage]
	_, targets := gamewire.DiregieStage(r, d.ID, s.stage)
	var chosen uint32
	for _, t := range targets {
		if node == t.Node {
			chosen = t.Dungeon
			break
		}
	}
	if chosen == 0 {
		return nil, nil, entryDenied("当前阶段无法从该据点入场，请选择已开放的战斗据点。")
	}
	if chosen != d.ID {
		for _, candidate := range m.course {
			if candidate.ID == chosen {
				d = candidate
				break
			}
		}
	}
	if d.ID != chosen || d.ID == 400002242 || uint32(town.Role.Level) < d.MinimumLevel || town.Role.Fame < d.MinimumFame {
		return nil, nil, entryDenied("据点未就绪或当前等级、名望不足。")
	}
	scene, room, err := m.scene(d, town.Position)
	if err != nil {
		return nil, nil, err
	}
	out := gamewire.DiregieMovement(r.Actor, 0, node, now)
	out = append(out, room...)
	out = append(out, gamewire.DiregieMoveAck(id, true))
	if d.ID == 100004683 || d.ID == 400002235 {
		out = append(out, gamewire.DiregieFinalSync(r, now)...)
	}
	s.stages[s.stage] = d
	s.encounter++
	scene.Run = fmt.Sprintf("%s-raid-%d-%d", s.key, s.stage, s.encounter)
	m.location, m.atCamp = node, false
	return scene, out, nil
}

// A retreat keeps the same target set. Only a confirmed clear advances
// the board. Neither path re-runs admission or loads a map on a timer.
func (m *raidSession) diregieReturn(now time.Time, s *soloRun, town *world.Session, scene *tutorial.Session, advance, ack bool) ([]gamewire.RaidPacket, error) {
	stage := s.stage
	if advance {
		stage++
	}
	if m.atCamp || m.location == 0 || stage >= len(s.stages) || m.roster.State != 2 || !m.paidSolo(s) {
		return nil, entryDenied("狄瑞吉攻坚战进度无效。")
	}
	delta, targets := gamewire.DiregieStage(m.roster, s.stages[stage].ID, stage)
	if len(targets) == 0 {
		return nil, entryDenied("无法加载下一处战斗据点。")
	}
	out := exitSolo(scene, town, ack)
	out = append(out, gamewire.DiregieMovement(m.roster.Actor, m.location, 0, now)...)
	if advance {
		out = append(out, delta...)
	}
	m.location, m.atCamp = 0, true
	s.stage, s.nextAt = stage, time.Time{}
	return append(out, diregiePrompt(m.roster, stage, len(s.stages))), nil
}
