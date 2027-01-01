package main

import (
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// Only an admitted sequential battle can be retried. The first Michaela
// encounter belongs to the board, and legions have a separate retry flow.
func (m *raidSession) paidSolo(s *soloRun) bool {
	r := m.roster
	return s != nil && s.key != "" && s.owner > 0 && s.owner == int64(r.Actor) &&
		r.Key != 0 && r.Party != 0 && r.Request.Raid == m.rule.Raid && r.Request.Difficulty() != "" &&
		s.content == uint16(m.rule.Raid) && s.content > 0 && s.content <= 15 &&
		!s.started.IsZero() && m.started.Equal(s.started) && m.readyAt.IsZero() &&
		s.stage >= 0 && s.stage < len(s.stages) && len(m.course) > 0 && len(s.result) == 0 &&
		(s.content != 15 || s.stage > 0)
}

func (m *raidSession) fightingSolo(current *tutorial.Session, s *soloRun) bool {
	if !m.paidSolo(s) || m.atCamp || m.roster.State != 2 || current == nil ||
		!current.Raid || !current.Active || !current.Loaded || current.RaidRoomCleared ||
		current.Completed || current.ResultPackets != nil || current.Role != s.owner || current.Actor != m.roster.Actor {
		return false
	}
	d := s.stages[s.stage]
	return d.ID == current.Dungeon.ID && len(d.Rooms) == 1 && d.Rooms[0].ID == current.Room.ID
}

// Current 56.7.15 delezieraid.{normal,hard,single,match,heroes}.ctp
// specifies the phase coin limits below. -1 means unlimited paid coins.
func (m *raidSession) armDiregieLife(current *tutorial.Session, s *soloRun) bool {
	if m.rule.Raid != 14 || !m.fightingSolo(current, s) {
		return false
	}
	if s.diregieBudget == nil {
		limits := map[string]int{"normal": 10, "hard": 24, "single": -1, "match": -1, "heroes": 16}
		limit, ok := limits[m.roster.Request.Difficulty()]
		if !ok {
			return false
		}
		s.diregieBudget = &tutorial.RaidReviveBudget{Limit: limit}
	}
	current.SetRaidReviveBudget(s.diregieBudget)
	return true
}

func (m *raidSession) soloDefeated(current *tutorial.Session, s *soloRun) bool {
	return current.PlayerDead() && m.fightingSolo(current, s)
}

func (m *raidSession) armSoloRetreat(current *tutorial.Session, s *soloRun, now time.Time) bool {
	if !m.soloDefeated(current, s) || !s.nextAt.IsZero() {
		return false
	}
	s.nextAt = now.Add(tutorial.SoloDeathTimeout)
	return true
}

// Supply the waiting or fighting state without sending N9 disband, N578
// removal, a new ballot, or a fresh board countdown.
func soloRosterState(r gamewire.RaidRoster) ([]gamewire.RaidPacket, error) {
	body, err := r.Full()
	if err != nil {
		return nil, err
	}
	state := gamewire.RaidPacket{ID: 574, Body: []byte{r.State, byte(r.Phase)}}
	switch r.Request.Raid {
	case 2:
		state = gamewire.RaidPacket{ID: 1511, Body: []byte{r.State, 0, 0}}
	case 14, 15:
		state.Body = []byte{r.State, 0, 0, 0, byte(r.Phase), 0, 0, 0}
		if r.Phase < 0 {
			state.Body[5], state.Body[6], state.Body[7] = 255, 255, 255
		}
	}
	return []gamewire.RaidPacket{{ID: 578, Body: body}, state}, nil
}

// C42/C72 leave the current encounter. Only C657 abandons the group.
// A timeout uses the same transition without a client command response.
func (m *raidSession) retreatSolo(current *tutorial.Session, town *world.Session, s *soloRun, id uint16, p []byte) ([]gamewire.RaidPacket, error) {
	if !m.fightingSolo(current, s) || town == nil || !town.Transient || town.Role.ID != s.owner ||
		town.Position.Town == 0 || town.Position.Area > 65535 {
		return nil, entryDenied("当前无法撤退，请等待地图加载完成。")
	}
	var out []gamewire.RaidPacket
	switch {
	case id == 0 && len(p) == 0 && current.PlayerDead():
	case id == 42 && len(p) == 0:
	case id == 72 && gamewire.IsMichaelaRetreat(p):
		out = append(out, gamewire.MichaelaRetreatAck())
	default:
		return nil, entryDenied("无效的攻坚战撤退请求。")
	}
	if m.rule.Raid == 14 {
		packets, err := m.diregieReturn(time.Now(), s, town, current, false, id == 42)
		if err != nil {
			return nil, err
		}
		return append(out, packets...), nil
	}
	r := m.roster
	r.State, r.Phase, r.Area = 0, -1, uint16(town.Position.Area)
	status, err := soloRosterState(r)
	if err != nil {
		return nil, err
	}
	out = append(out, exitSolo(current, town, id == 42)...)
	out = append(out, status...)
	m.roster, m.atCamp = r, true
	s.nextAt = time.Time{}
	return append(out, soloNotice(r.Actor, fmt.Sprintf("已撤回营地。再次开始攻坚战可重试第 %d/%d 关，无需重新支付入场费用。退出攻坚队将放弃进度。", s.stage+1, len(s.stages)))), nil
}

func (m *raidSession) handleSolo(now time.Time, c channel.Config, home catalog.Dungeon, role characters.Role, town *world.Session, id uint16, p []byte, s *soloRun) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if !m.atCamp || m.roster.State != 0 || id != 650 && id != 658 && id != 2089 && id != 656 && id != 661 {
		out, err := m.handle(now, c, home, role, town, id, p)
		return nil, out, err
	}
	if !m.paidSolo(s) || s.owner != role.ID || now.Before(s.started) || id == 656 || id == 661 {
		return nil, nil, entryDenied("请继续当前攻坚战，或退出攻坚队后重新创建。")
	}
	// A second start on an active roster performs the normal channel,
	// owner, command and admission checks and only acknowledges the command.
	// Work on a copy until the replacement scene is complete.
	next := *m
	next.roster.State, next.roster.Phase = 2, 0
	if id == 650 {
		next.rule.Normal, next.rule.Single, next.rule.Hard = nil, nil, nil
		out, err := next.handle(now, c, home, role, town, id, p)
		return nil, out, err
	}
	if id == 2089 {
		req, err := gamewire.DecodeMichaelaStart(p)
		if err != nil || req.Action != 1 || m.rule.Raid == 2 {
			return nil, nil, entryDenied("无效的攻坚战继续请求。")
		}
	} else if m.rule.Raid != 2 || len(p) != 0 {
		return nil, nil, entryDenied("无效的攻坚战继续请求。")
	}
	out, err := next.handle(now, c, home, role, town, id, p)
	if err != nil {
		return nil, nil, err
	}
	if !m.waitingArea(town.Position.Area) && !(m.rule.Raid == 15 && town.Position.Area == 1) {
		return nil, nil, entryDenied("请返回攻坚战等候区域后再继续。")
	}
	d := s.stages[s.stage]
	level, fame := max(d.MinimumLevel, m.course[0].MinimumLevel), max(d.MinimumFame, m.course[0].MinimumFame)
	if uint32(role.Level) < level || role.Fame < fame {
		return nil, nil, entryDenied(fmt.Sprintf("本关需要 %d 级、名望 %d，已保留进度。", level, fame))
	}
	scene, room, err := next.scene(d, town.Position)
	if err != nil {
		return nil, nil, err
	}
	next.atCamp = false
	next.roster.Area, next.roster.Fame = uint16(town.Position.Area), role.Fame
	arrival := s.arrival(&next)
	status, err := soloRosterState(next.roster)
	if err != nil {
		return nil, nil, err
	}
	s.encounter++
	scene.Run = fmt.Sprintf("%s-raid-%d-%d", s.key, s.stage, s.encounter)
	*m = next
	out = append(out, status...)
	out = append(out, room...)
	out = append(out, arrival...)
	return scene, append(out, s.stagePacket()), nil
}
