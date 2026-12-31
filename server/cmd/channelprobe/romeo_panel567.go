package main

import (
	"context"
	"encoding/binary"
	"time"

	"dnflocal/internal/characters"
)

const romeoPanelOpcode567 = 2331
const romeoEvent567 = 2666

// LightSpec is a single mixed-scope list, unlike the band's separate
// account and character notifications. There is no event ID before count.
func romeoPanelBody567(p characters.RomeoPanel567) []byte {
	// Romeo settles by mail on completion; none of these rows await a click.
	return lightSpecBody567(p.Progress[:], nil)
}

func lightSpecBody567(progress []uint16, canClaim func(int) bool) []byte {
	n := len(progress)
	// One-byte count, n eight-byte rows, playSeconds (unused), zero padding.
	b := make([]byte, (1+8*n+4+7)&^7)
	b[0] = byte(n)
	for i, count := range progress {
		row := b[1+8*i:]
		row[0] = byte(i)
		binary.LittleEndian.PutUint16(row[1:], count)
		// LightSpec byte 4 is the live claim button. At the goal, zero
		// means already paid. Setting it for paid rows leaves a red dot.
		if canClaim != nil && canClaim(i) {
			row[4] = 1
		}
	}
	return b
}

func (s *activitySession) sendRomeoPanel567(p characters.RomeoPanel567) error {
	if err := s.send(0, romeoPanelOpcode567, romeoPanelBody567(p)); err != nil {
		return err
	}
	if s.log != nil {
		s.log(map[string]any{"kind": "romeo_567_panel", "role": s.role, "command": romeoPanelOpcode567, "progress": p.Progress, "claimed": p.Claimed})
	}
	return nil
}

func (s *activitySession) pushRomeoPanel567(now time.Time) error {
	if !s.v567 || s.trialMissions567 || s.role <= 0 || s.attendance.plan == nil {
		return nil
	}
	p, err := s.store.RomeoPanel567(context.Background(), s.role, now)
	if err != nil || !p.Active {
		return err
	}
	return s.sendRomeoPanel567(p)
}

// C681 synchronizes the current list, C680 acknowledges a previously
// committed automatic mail. Neither path advances progress or issues mail.
func (s *activitySession) handleRomeoPanel567(op uint16, body []byte, now time.Time) (bool, error) {
	if !s.v567 || s.role <= 0 || s.attendance.plan == nil || (op != 680 && op != 681) ||
		len(body) < 4 || binary.LittleEndian.Uint32(body) != romeoEvent567 {
		return false, nil
	}
	req := characters.LocalAttendanceAction{Event: romeoEvent567}
	reject := func() (bool, error) {
		return true, s.send(1, op, attendanceReply(op, req, 8))
	}
	// The C681 callback has space for ten words plus the event ID. Only
	// accept padding beyond the last word or beyond the C680 mission index.
	alignment, wordsEnd := 8, 8
	if op == 681 {
		alignment, wordsEnd = 16, 44
	}
	if len(body) < alignment || len(body) > 64 || len(body)%alignment != 0 {
		return reject()
	}
	wordsEnd = min(wordsEnd, len(body))
	for _, v := range body[wordsEnd:] {
		if v != 0 {
			return reject()
		}
	}
	p, err := s.store.RomeoPanel567(context.Background(), s.role, now)
	if err != nil || !p.Active {
		s.report("romeo-panel", err)
		return reject()
	}
	if err = s.sendRomeoPanel567(p); err != nil {
		return true, err
	}
	if op == 680 {
		id := binary.LittleEndian.Uint32(body[4:])
		if id >= uint32(len(p.Claimed)) || !p.Claimed[id] {
			return reject()
		}
	}
	reply := attendanceReply(op, req, 0)
	copy(reply[5:], body[4:wordsEnd])
	return true, s.send(1, op, reply)
}
