package main

import (
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
)

// The server's authoritative run prevents a new buff grant per room or
// replay. N1814 gives the selected native effect before N473 activates its
// one-match PVF definition; no cost or persistent state changes here.
type guildTrainerDungeon567 struct {
	role int64
	run  string
	buff uint32
}

func (s *guildTrainerDungeon567) leave(role int64, send func(byte, uint16, []byte) error) error {
	if s.role == role && s.buff != 0 {
		b, e := gamewire.GuildTrainerMatchBuffRemove567(s.buff)
		if e != nil {
			return e
		}
		if e = send(0, 474, b); e != nil {
			return e
		}
	}
	*s = guildTrainerDungeon567{}
	return nil
}
func (s *guildTrainerDungeon567) enter(role int64, run string, m characters.GuildTrainerMatch567, send func(byte, uint16, []byte) error) (bool, error) {
	if role <= 0 || run == "" {
		return false, fmt.Errorf("trainer match has no verified run")
	}
	if s.role == role && s.run == run {
		return false, nil
	}
	if e := s.leave(role, send); e != nil {
		return false, e
	}
	if m.Buff == 0 {
		s.role = role
		s.run = run
		return false, nil
	}
	b, e := gamewire.GuildTrainerMatchBuffAdd567(m.Buff)
	if e != nil {
		return false, e
	}
	if e = send(0, 1814, append([]byte(nil), m.States[:]...)); e != nil {
		return false, e
	}
	if e = send(0, 473, b); e != nil {
		return false, e
	}
	s.role, s.run, s.buff = role, run, m.Buff
	return true, nil
}
