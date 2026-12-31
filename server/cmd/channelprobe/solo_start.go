package main

import (
	"context"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func (m *raidSession) checkEntry(town *world.Session, fatigue uint16) ([]characters.DungeonEntryCost, error) {
	if m.roster.Request.MichaelaJudgment() {
		if m.rule.Raid != 15 || m.judgment == nil || fatigue != 0 || !m.judgment.Dungeons[m.judgment.Home].NoFatigue {
			return nil, entryDenied("审判入场数据不完整，未消耗材料或疲劳。")
		}
		return nil, nil
	}
	tickets := m.tickets()
	if len(tickets) == 0 && fatigue == 0 {
		return nil, nil
	}
	if town.Store == nil {
		return nil, entryDenied("读取角色入场材料失败。")
	}
	ctx := context.Background()
	if len(tickets) == 0 {
		return nil, town.Store.CheckDungeonEntry(ctx, town.Role.ID, fatigue, nil)
	}
	var denied error
	for _, ticket := range tickets {
		costs := []characters.DungeonEntryCost{{Amount: ticket.Count, Alternatives: []characters.DungeonEntryMaterial{{Template: ticket.Item, Name: fmt.Sprintf("攻坚战门票(%d)", ticket.Item)}}}}
		denied = town.Store.CheckDungeonEntry(ctx, town.Role.ID, fatigue, costs)
		if denied == nil {
			return costs, nil
		}
	}
	return nil, denied
}

func (m *raidSession) waitingArea(area uint32) bool {
	// Fiend War uses a separate guide waiting room in town 57.
	if m.rule.Raid == 2 && m.roster.Request.Difficulty() == "single" {
		return area == 33 || area == 2
	}
	return area == 2
}

func (m *raidSession) startSolo(now time.Time, role characters.Role, town *world.Session, id uint16, p []byte) ([]gamewire.RaidPacket, error) {
	r := m.roster
	if r.Key == 0 {
		return nil, entryDenied("请先创建攻坚队。")
	}
	if len(m.course) == 0 {
		return nil, entryDenied("缺少当前攻坚战的地图或奖励数据，已保留攻坚队。")
	}
	var mode byte
	if m.rule.Raid == 2 {
		if id != 658 || len(p) != 0 {
			return nil, entryDenied("超时空漩涡开战请求无效。")
		}
	} else {
		req, err := gamewire.DecodeMichaelaStart(p)
		if id != 2089 || err != nil || req.Action != 1 {
			return nil, entryDenied("攻坚战开战请求无效。")
		}
		mode = req.NativeMode
	}
	if r.State != 0 {
		return []gamewire.RaidPacket{{Kind: 1, ID: id, Body: []byte{1}}}, nil
	}
	if !m.waitingArea(town.Position.Area) {
		return nil, entryDenied("请前往攻坚战等候区域后开始。")
	}
	first := m.course[0]
	if role.Fame < first.MinimumFame || uint32(role.Level) < first.MinimumLevel {
		return nil, entryDenied(fmt.Sprintf("攻坚战需要 %d 级、名望 %d，当前名望 %d。", first.MinimumLevel, first.MinimumFame, role.Fame))
	}
	if r.Request.Difficulty() == "" {
		return nil, entryDenied("该攻坚战不支持所选难度。")
	}
	if _, err := m.checkEntry(town, first.EntryFatigue); err != nil {
		return nil, err
	}
	r.Fame, r.Area = role.Fame, uint16(town.Position.Area)
	r.State, r.Phase, r.Party, r.PartySlot = 1, -1, 1, 0
	if m.rule.Raid == 3 || m.rule.Raid == 13 {
		r.PartySlot = 11
	}
	var out []gamewire.RaidPacket
	var err error
	var delay time.Duration
	switch m.rule.Raid {
	case 13:
		out, err = gamewire.InaeStartPackets(r, mode)
		delay = gamewire.InaeStartDelay
	case 14:
		out, err = gamewire.DiregieStartPackets(r, mode)
		delay = gamewire.DiregieStartDelay
	default:
		out, err = gamewire.LegacyStartPackets(r, mode)
		delay = gamewire.LegacyStartDelay(m.rule.Raid)
		if m.rule.Raid == 3 && r.Request.Difficulty() == "single" {
			delay = 25 * time.Second
		}
	}
	if err != nil {
		return nil, err
	}
	m.roster, m.countdown, m.readyAt = r, now, now.Add(delay)
	return out, nil
}

func (m *raidSession) enterSolo(now time.Time, home catalog.Dungeon, town *world.Session, role *characters.Role, s *soloRun) (*tutorial.Session, []gamewire.RaidPacket, error) {
	r := m.roster
	if r.Request.MichaelaJudgment() {
		return m.enterJudgment(now, home, town, role, s)
	}
	if m.readyAt.IsZero() || now.Before(m.readyAt) || r.State != 1 || role.ID != int64(r.Actor) || town.Role.ID != role.ID || len(m.course) == 0 || !town.Transient || r.Request.Raid != m.rule.Raid {
		return nil, nil, fmt.Errorf("invalid raid countdown or owner")
	}
	first := m.course[0]
	if m.rule.Raid == 15 {
		first.MinimumFame = max(first.MinimumFame, home.MinimumFame)
		first.MinimumLevel = max(first.MinimumLevel, home.MinimumLevel)
		first.EntryFatigue = home.EntryFatigue
	}
	if role.Fame < first.MinimumFame || uint32(role.Level) < first.MinimumLevel {
		return nil, nil, entryDenied("开战时等级或名望不足，请检查身上的装备。")
	}
	costs, err := m.checkEntry(town, first.EntryFatigue)
	if err != nil {
		return nil, nil, err
	}
	var out, room []gamewire.RaidPacket
	var scene *tutorial.Session
	stages := m.course
	if m.rule.Raid == 15 {
		scene, out, err = m.enter(now, home, role.ID, town.Position)
	} else {
		if !m.waitingArea(town.Position.Area) {
			return nil, nil, entryDenied("角色已离开攻坚战等候区域。")
		}
		if m.rule.Raid == 14 {
			stages, err = m.diregiePlan()
		} else {
			scene, room, err = m.scene(first, town.Position)
		}
		if err != nil {
			return nil, nil, err
		}
		r.State, r.Phase = 2, 0
		switch m.rule.Raid {
		case 13:
			out, err = gamewire.InaeWorldPackets(r, now)
			if err == nil && !m.partySent {
				var party []gamewire.RaidPacket
				party, err = gamewire.InaePartyPackets(r, nil)
				out = append(out, party...)
			}
		case 14:
			out, err = gamewire.DiregieWorldPackets(r, now)
		default:

			out, err = gamewire.LegacyWorldPackets(r, now)
			if err == nil && !m.partySent {
				var party []gamewire.RaidPacket
				party, err = gamewire.LegacyPartyPackets(r, nil)
				out = append(out, party...)
			}

		}
	}
	if err != nil {
		return nil, nil, err
	}
	updates, err := s.pay(now, town, role, uint16(m.rule.Raid), first.EntryFatigue, costs, 0)
	if err != nil {
		return nil, nil, err
	}
	out = append(updates, out...)
	if m.rule.Raid != 15 {
		m.roster, m.readyAt, m.started = r, time.Time{}, now
		s.stages = stages
		if m.rule.Raid == 14 {
			m.atCamp, m.location = true, 0
			return nil, append(out, diregiePrompt(r, 0, len(stages))), nil
		}
		out = append(out, room...)
		out = append(out, s.arrival(m)...)
		out = append(out, s.stagePacket())
	}
	return scene, out, nil
}
