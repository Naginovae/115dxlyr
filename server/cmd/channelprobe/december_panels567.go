package main

import (
	"context"
	"encoding/binary"
	"time"

	"dnflocal/internal/characters"
)

// Only ordinary channels install an attendance plan. Run these notifications
// on the existing connection loop, never from a timer or the logout flush.
func (s *activitySession) refreshDay567(now time.Time) {
	local := now.In(cnTime567)
	boundary := time.Date(local.Year(), local.Month(), local.Day(), 6, 0, 0, 0, cnTime567)
	if !now.Before(boundary) {
		boundary = boundary.AddDate(0, 0, 1)
	}
	s.dayRefresh567 = boundary
	s.report("new-year-panel", s.pushYearPanel567(now))
	s.report("romeo-panel", s.pushRomeoPanel567(now))
	if s.trialMissions567 {
		_, err := s.trialPanel567(now, characters.Destiny3MissionStep{})
		s.report("trial-missions", err)
	}
	if s.ascensionSource567 != "" {
		s.report("ascension-panel", s.syncAscension567(s.ascensionSource567, now))
	}
}

func (s *activitySession) tickPanels567(now time.Time) {
	if !s.dayRefresh567.IsZero() && !now.Before(s.dayRefresh567) {
		s.refreshDay567(now)
	}
	if !s.boardRefresh567.IsZero() && !now.Before(s.boardRefresh567) {
		s.settleChampionship567(now)
		s.report("championship-clock", s.pushChampionship567(championshipAt567(now)))
	}
}

// The daily mission window can also submit C681(365,1) for a qualifying
// chat. Only validated C17 and committed dungeon clears may credit a day.
// Both pressed buttons and repeated requests reflect existing mail receipts.
func (s *activitySession) yearRequest567(op uint16, body []byte, now time.Time) error {
	req := characters.LocalAttendanceAction{Event: 365}
	reject := func() error { return s.send(1, op, attendanceReply(op, req, 8)) }
	read := binary.LittleEndian.Uint32
	if len(body) != 16 || read(body[12:]) != 0 {
		return reject()
	}
	group, day := read(body[4:]), read(body[8:])
	p, err := s.store.YearPanel567(context.Background(), s.role, now)
	if err != nil || p.Day == 0 {
		s.report("new-year-request", err)
		return reject()
	}
	if err = s.sendYearPanel567(p); err != nil {
		return err
	}
	switch op {
	case 681:
		if group != 1 || day != 0 {
			return reject()
		}
	case 680:
		if day == 0 || day > uint32(p.Day) {
			return reject()
		}
		mask := uint32(1) << (day - 1)
		if !(group == 1 && p.Claimed&mask != 0 || group == 2 && p.Milestones&mask != 0) {
			return reject()
		}
	default:
		return reject()
	}
	reply := attendanceReply(op, req, 0)
	copy(reply[5:], body[4:12])
	return s.send(1, op, reply)
}

// The 56.7 championship window consumes two fixed records. N3033 contains
// the public bracket, N3035 the role's votes. N3034 is a separate replay
// stream, whose completion requests another board. Never echo it on C681.
func championshipPanels567(b championshipBoard567) (board, personal []byte) {
	board, personal = make([]byte, 539), make([]byte, 154)
	// The client uses -1 for no personal selection, including previous bouts.
	for i := 84; i <= 133; i++ {
		personal[i] = 0xff
	}
	day := 0
	if len(b.Rounds[0]) > 0 {
		start := b.Rounds[0][0].Start
		first := time.Date(2026, 12, 10, 0, 0, 0, 0, cnTime567)
		day = int(start.Sub(first) / (24 * time.Hour))
		for i, pair := range b.Rounds[0] {
			board[11+2*i], board[12+2*i] = pair.Left, pair.Right
		}
		// Flatten settled bouts in 8/4/2/1 order. Positions 27..41
		// are for this session, 46..90 keep all three sessions today.
		for session := 0; session <= b.Session; session++ {
			rounds := b.Rounds
			if session < b.Session {
				rounds = championshipDraw567(start, session)
			}
			index := 0
			for _, matches := range rounds {
				for _, match := range matches {
					board[46+15*session+index] = match.Winner
					if session == b.Session {
						board[27+index] = match.Winner
					}
					index++
				}
			}
			board[42+session] = rounds[3][0].Winner
		}
	}
	put := binary.LittleEndian.PutUint32
	put(board, uint32(day))
	board[4], board[5] = byte(b.Session), byte(b.Round)
	switch b.Phase {
	case championshipVote567:
		board[6] = 1
	case championshipLock567:
		board[6] = 2
	case championshipFight567:
		board[6] = 3
	}
	put(board[7:], b.Remain)
	put(personal, uint32(day*100+b.Session*10+b.Round))
	return board, personal
}

func (s *activitySession) pushChampionship567(b championshipBoard567) error {
	s.boardRefresh567 = time.Time{}
	s.championshipShown567 = false
	if !b.Active {
		return nil
	}
	board, personal := championshipPanels567(b)
	if s.store != nil && len(b.Rounds[0]) > 0 {
		votes, err := s.store.ChampionshipVotes567(context.Background(), s.role, int(binary.LittleEndian.Uint32(board)))
		if err != nil {
			return err
		}
		fillChampionshipVotes567(b, board, personal, votes)
	}
	if err := s.send(0, 3033, board); err != nil {
		return err
	}
	if err := s.send(0, 3035, personal); err != nil {
		return err
	}
	s.boardRefresh567 = b.Next
	if b.Phase == championshipVote567 && b.Remain > 120 {
		s.boardRefresh567 = b.Next.Add(-time.Duration(b.Remain-120) * time.Second)
	}
	s.championshipShown567 = true
	s.championshipKey567 = int(binary.LittleEndian.Uint32(personal))
	if s.log != nil {
		s.log(map[string]any{"kind": "championship_567_panel", "role": s.role, "session": b.Session, "round": b.Round, "phase": board[6], "remaining": b.Remain})
	}
	return nil
}

func (s *activitySession) championshipRequest567(op uint16, body []byte, seq uint16, now time.Time) error {
	req := characters.LocalAttendanceAction{Event: 2877}
	reject := func() error { return s.send(1, op, attendanceReply(op, req, 8)) }
	if op != 681 || len(body) < 8 {
		return reject()
	}
	action := binary.LittleEndian.Uint32(body[4:])
	if action == 1 {
		return s.championshipVote567(body, seq, now)
	}
	if action != 0 || len(body) != 16 || binary.LittleEndian.Uint64(body[8:]) != 0 {
		return reject()
	}
	s.settleChampionship567(now)
	b := championshipAt567(now)
	if !b.Active {
		return reject()
	}
	if err := s.pushChampionship567(b); err != nil {
		return err
	}
	return s.send(1, op, attendanceReply(op, req, 0))
}
