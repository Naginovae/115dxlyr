package main

import (
	"fmt"
	"time"

	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// Timer transitions run on the same goroutine as C39/C40/C41/C72/C2367.
// Commit a new snapshot only after all destination and board packets exist.
func (m *raidSession) tickJudgment(now time.Time, s *soloRun, town *world.Session, cur *tutorial.Session) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if !m.activeJudgment(now, s, town, cur) {
		return nil, nil, fmt.Errorf("judgment timer has no owned scene")
	}
	b := m.battle
	old := b.board
	killed := m.judgmentBossCleared(cur)
	if old.Phase != 3 && now.Sub(s.started) >= gamewire.MichaelaJudgmentDuration && !killed {
		out := []gamewire.RaidPacket{soloNotice(m.roster.Actor, "本次审判已超时，攻坚结束，未消耗周奖励次数。")}
		m.returnToRecruitment(town)
		out = append(out, exitSolo(cur, town, false)...)
		out = append(out, m.leave()...)
		*s = soloRun{}
		return nil, out, nil
	}
	if m.location == 0 {
		next, err := old.Advance(now.Sub(s.started))
		if err != nil {
			return nil, nil, err
		}
		var out []gamewire.RaidPacket
		if next != old {
			out, err = judgmentView(next).RefreshPackets(m.roster, judgmentView(old))
			if err != nil {
				return nil, nil, err
			}
			out = append(out, soloNotice(m.roster.Actor, "审判作战地图已更新，请重新选择目标。"))
			b.board = next
		}
		m.scheduleJudgment(s)
		return nil, out, nil
	}
	timedShow := old.Phase == 3 && m.location == 300 && cur.Loaded && !b.showEnd.IsZero() && !now.Before(b.showEnd)
	if !killed && !timedShow {
		if cur.PlayerDead() && old.Phase != 3 {
			return m.retreatJudgment(now, s, town, cur, 0)
		}
		m.scheduleJudgment(s)
		return nil, nil, nil
	}
	next := old
	var err error
	if killed {
		next, err = old.Clear(m.location, cur.Dungeon.ID)
	} else {
		next, err = old.FinishShow()
	}
	if err != nil {
		return nil, nil, err
	}
	previous := judgmentView(old)
	out, err := previous.ClearPackets(m.roster, m.location)
	if err != nil {
		return nil, nil, err
	}
	if next.Finished() {
		if !next.CanSettle() || old.Phase != 3 || m.location != 300 || cur.Dungeon.ID != m.judgment.Objects["5P_LAST_SHOW"].Dungeon {
			return nil, nil, fmt.Errorf("unconfirmed judgment finale")
		}
		// Cache the first roll on s even if SQLite is temporarily unavailable.
		// SettleSolo writes both the weekly receipt and mail in one transaction.
		earned, err := s.settleRoll(now, town, 15, int(m.judgment.WeeklyRewards), m.judgment.RollRewards)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, gamewire.SoloVictoryPackets(m.roster, now.Sub(s.started))...)
		out = append(out, soloFinished(m.roster.Actor, earned))
		m.returnToRecruitment(town)
		out = append(out, exitSolo(cur, town, false)...)
		out = append(out, m.leave()...)
		*s = soloRun{}
		return nil, out, nil
	}
	if next.Phase == 1 {
		next, err = next.Advance(now.Sub(s.started))
		if err != nil {
			return nil, nil, err
		}
	}
	view := judgmentView(next)
	refresh, err := view.RefreshPackets(m.roster, previous)
	if err != nil {
		return nil, nil, err
	}
	if alive := cur.RaidExitLife(); len(alive) > 0 {
		out = append(out, gamewire.RaidPacket{ID: 32, Body: alive})
	}
	destination := m.judgment.Dungeons[m.judgment.Home]
	location := uint32(0)
	if next.Phase == 3 {
		location = 300
		var ok bool
		destination, ok = next.Target(location)
		if !ok {
			return nil, nil, fmt.Errorf("missing judgment closing location")
		}
	}
	scene, install, err := m.judgmentScene(s, town, destination)
	if err != nil {
		return nil, nil, err
	}
	if location != 0 {
		move, e := view.NextPackets(m.roster, cur.Dungeon.ID, m.location, location, install, now.Sub(s.started))
		if e != nil {
			return nil, nil, e
		}
		out = append(out, refresh...)
		out = append(out, move...)
	} else {
		back, e := previous.TravelPackets(m.roster, cur.Dungeon.ID, destination.ID, m.location, install, now.Sub(s.started), false)
		if e != nil {
			return nil, nil, e
		}
		if len(back) == 0 || back[0].Kind != 1 || back[0].ID != 2367 {
			return nil, nil, fmt.Errorf("missing return-to-lobby response")
		}
		// The automatic return follows a C39, not a location request.
		out = append(out, back[1:]...)
		out = append(out, refresh...)
		msg := "作战点已通关。请在作战地图继续选择目标。"
		if next.Phase == 2 {
			msg = "审判已进入第二阶段。请在作战地图选择米歇尔继续挑战。"
		}
		out = append(out, soloNotice(m.roster.Actor, msg))
	}
	b.coinsUsed += cur.RaidCoinsUsed()
	cur.Exit()
	m.location, b.board = location, next
	if location != 0 {
		s.encounter++
	}
	m.scheduleJudgment(s)
	return scene, out, nil
}
