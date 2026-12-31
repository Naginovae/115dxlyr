package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// LightSpec (2666) has only one definition per client. Opt in only for
// the matching trial client. Keep the Romeo counters and mail independent.
func (a *localActivities) installTrialMissions567(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "destiny3-missions-567.txt"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(raw)) != "1022_DUD3_Mission" || !a.v567 {
		return fmt.Errorf("unexpected Destiny III mission binding")
	}
	entry, ok := a.calendar[romeoEvent567]
	if !ok {
		return fmt.Errorf("missing 2666 calendar entry")
	}
	entry.Title = "命运抉择：神之试炼"
	entry.Start = uint32(time.Date(2026, 10, 22, 6, 0, 0, 0, cnTime567).Unix())
	entry.End = uint32(time.Date(2033, 12, 31, 23, 59, 59, 0, cnTime567).Unix())
	a.calendar[romeoEvent567] = entry
	a.trialMissions567 = true
	return nil
}

func (s *activitySession) trialPanel567(now time.Time, step characters.Destiny3MissionStep) (characters.Destiny3Missions, error) {
	p, err := s.store.ProgressDestiny3Missions(context.Background(), s.role, now, step)
	if err != nil {
		return p, err
	}
	return p, s.sendTrialMissions567(p)
}

func (s *activitySession) sendTrialMissions567(p characters.Destiny3Missions) error {
	if s.log != nil {
		s.log(map[string]any{"kind": "destiny3_missions", "role": s.role, "progress": p.Progress, "claimed": p.Claimed, "mails": p.Mailed, "pending": p.Pending})
	}
	return s.send(0, romeoPanelOpcode567, lightSpecBody567(p.Progress[:], p.CanClaim))
}

func (s *activitySession) trialRequest567(op uint16, body []byte, now time.Time) error {
	req := characters.LocalAttendanceAction{Event: romeoEvent567}
	reject := func() error { return s.send(1, op, attendanceReply(op, req, 8)) }
	if len(body) < 8 || len(body) > 48 || len(body)%8 != 0 {
		return reject()
	}
	end := min(len(body), 44)
	if op == 680 {
		end = 8
		if binary.LittleEndian.Uint32(body[4:]) >= 10 {
			return reject()
		}
	}
	for _, b := range body[end:] {
		if b != 0 {
			return reject()
		}
	}
	var p characters.Destiny3Missions
	var err error
	id := binary.LittleEndian.Uint32(body[4:])
	if op == 680 {
		p, err = s.store.ClaimDestiny3Mission(context.Background(), s.role, now, id)
	} else {
		p, err = s.store.ProgressDestiny3Missions(context.Background(), s.role, now, characters.Destiny3MissionStep{})
	}
	if err != nil {
		s.report("trial-panel", err)
		return reject()
	}
	if op == 680 && !p.Claimed[id] {
		if err = reject(); err != nil {
			return err
		}
		if err = s.sendTrialMissions567(p); err != nil {
			return err
		}
		if p.Pending {
			return s.notice567("邮箱已满，请清理后重新领取。")
		}
		return s.notice567("本项试炼任务未完成。")
	}
	ack := attendanceReply(op, req, 0)
	copy(ack[5:], body[4:end])
	if err = s.send(1, op, ack); err != nil {
		return err
	}
	if err = s.sendTrialMissions567(p); err != nil {
		return err
	}
	if op == 680 {
		if p.Mailed > 0 {
			return s.notice567("命运抉择任务奖励已发至当前角色邮箱。")
		}
		return s.notice567("本账号已领取该任务奖励，请查收领取角色的邮件。")
	}
	return nil
}

func (s *activitySession) trialChoice567(run *destiny3Run, body []byte) {
	if !s.trialMissions567 || run.finished || run.completed >= len(run.boards) || !run.scene.Loaded || run.scene.PlayerDead() {
		return
	}
	words, err := gamewire.DecodeDestiny3Choice(body)
	// C1897 starts with a reserved zero, even after the phase changes.
	if err != nil || words[0] != 0 || words[1] > 5 || words[1] == 4 || words[3] != 0 {
		return
	}
	// Opening choices occur before the first node. A second report for
	// the same choice, including C681(4171,9), must not add progress.
	step := characters.Destiny3MissionStep{Run: run.key, Phase: run.completed, Node: max(run.last, 0), Choice: true}
	_, err = s.trialPanel567(time.Now(), step)
	s.report("trial-choice", err)
}

// Called only after a new C1945 route node has passed the grid, scene
// and phase checks, including the durable boss settlement for terminal nodes.
func (s *activitySession) trialNode567(run *destiny3Run, body []byte) {
	if !s.trialMissions567 {
		return
	}
	stage, id, marked, err := gamewire.DecodeDestiny3Node(body)
	if err != nil {
		return
	}
	board := run.boards[stage]
	n, ok := run.rules.grids.Node(stage+1, int(board[0]), int(board[1]), id)
	if !ok {
		return
	}
	// Only visible combat rooms can be selected for an abyss incursion.
	hell := marked && !n.Hidden && (n.Type == 2 || n.Type == 4)
	step := characters.Destiny3MissionStep{Run: run.key, Phase: stage, Node: id, Chest: n.Type == 7, Hell: hell}
	if id != 0 {
		// The shop counter accumulates across phases, including spent
		// tokens. A signed-negative value cannot be a valid gain.
		if gained := int32(binary.LittleEndian.Uint32(body[3:])); gained > 0 {
			step.Shop = uint32(gained)
		}
	}
	_, err = s.trialPanel567(time.Now(), step)
	s.report("trial-node", err)
}
