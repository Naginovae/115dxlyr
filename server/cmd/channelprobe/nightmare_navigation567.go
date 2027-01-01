package main

import (
	"dnflocal/internal/gamewire"
	"fmt"
	"slices"
	"time"
)

// The older real local Conquest115 C72 handler distinguishes result
// navigation from combat retreat. Its exact 16-byte settlement ACK base
// is 010102c52024763f0000000000000000, with state and option replaced.
func nightmareNavigationAck567(state, option byte) gamewire.RaidPacket {
	b := gamewire.OrderNavigation(2)
	b[1], b[2] = state, option
	return gamewire.RaidPacket{Kind: 1, ID: 72, Body: b}
}

func (s *conquestSession) nightmareNavigation567(now time.Time, c conquestClient, p []byte) ([]gamewire.RaidPacket, error) {
	if len(p) != 16 || p[0] < 1 || p[0] > 2 || p[1] > 3 || p[2] > 1 {
		return nil, fmt.Errorf("invalid Nightmare C72 navigation")
	}
	state, opt := p[0], p[1]
	ack := nightmareNavigationAck567(state, opt)
	if state == 2 || opt == 3 {
		if s.phase != conquestCleared && s.phase != conquestRewarded {
			return nil, fmt.Errorf("Nightmare result acknowledgement before clear")
		}
		return []gamewire.RaidPacket{ack}, nil
	}
	if s.phase == conquestPlaying {
		if opt != 2 {
			return nil, fmt.Errorf("Nightmare navigation before clear")
		}
		return s.retreat(now, c, 72)
	}
	if s.phase != conquestCleared && s.phase != conquestRewarded {
		return nil, fmt.Errorf("Nightmare result unavailable")
	}
	if opt == 1 || opt == 2 {
		if s.phase == conquestCleared {
			if err := s.settle(c); err != nil {
				return nil, err
			}
		}
		return append([]gamewire.RaidPacket{ack}, s.leave(c, 0)...), nil
	}
	// Only a delivered result can authorize a fresh challenge. This preserves
	// the prior score/attempt and reruns admission with a new run identifier.
	if s.phase != conquestRewarded || s.result == nil || s.scene == nil || !s.scene.RaidRoomCleared || !s.paid ||
		slices.ContainsFunc(p[3:], func(v byte) bool { return v != 0 }) {
		return nil, fmt.Errorf("Nightmare F10 requires settled result and exact zero tail")
	}
	next := conquestSession{course: s.course, key: s.key, owner: s.owner, matching: s.matching, party: slices.Clone(s.party), phase: conquestParty, view: gamewire.ConquestState{Content: 32}}
	packets, err := next.begin(now, c, gamewire.ConquestCommand{Content: 32})
	if err != nil {
		return nil, err
	}
	if next.phase != conquestCountdown || next.run == s.run || len(packets) == 0 || packets[0].ID != 2285 || packets[0].Kind != 1 {
		return nil, fmt.Errorf("invalid Nightmare fresh entry")
	}
	packets[0] = ack
	s.scene.Exit()
	*s = next
	return packets, nil
}
