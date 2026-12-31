package main

import (
	"context"
	"encoding/binary"
	"time"

	"dnflocal/internal/characters"
)

const yearPanelOpcode567 = 1536

// The CN 56.7 daily mission panel reads two days, a counted vector of
// per-day progress values, then four masks and an additional day count.
// Neither an event ID nor a gap before the first uint32 is present.
func yearPanelBody567(p characters.YearPanel567) []byte {
	n := len(p.Progress)
	b := make([]byte, (3+4*n+4*4+1+15)&^15)
	b[0], b[1], b[2] = p.Day, p.Target, byte(n)
	off := 3
	for _, value := range p.Progress {
		binary.LittleEndian.PutUint32(b[off:], value)
		off += 4
	}
	for _, value := range [...]uint32{p.Completed, p.OnTime, p.Claimed, p.Milestones} {
		binary.LittleEndian.PutUint32(b[off:], value)
		off += 4
	}
	// This edition has no additional credited days. Keep the final byte
	// and transport padding at zero.
	return b
}

func (s *activitySession) sendYearPanel567(p characters.YearPanel567) error {
	if p.Day == 0 {
		return nil
	}
	if err := s.send(0, yearPanelOpcode567, yearPanelBody567(p)); err != nil {
		return err
	}
	if s.log != nil {
		s.log(map[string]any{"kind": "year_567_panel", "role": s.role, "command": yearPanelOpcode567, "day": p.Day, "target": p.Target,
			"completed": p.Completed, "on_time": p.OnTime, "claimed": p.Claimed, "milestones": p.Milestones})
	}
	return nil
}

func (s *activitySession) pushYearPanel567(now time.Time) error {
	if !s.v567 || s.role <= 0 || s.attendance.plan == nil {
		return nil
	}
	p, err := s.store.YearPanel567(context.Background(), s.role, now)
	if err != nil {
		return err
	}
	return s.sendYearPanel567(p)
}
