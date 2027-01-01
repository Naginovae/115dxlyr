package main

import (
	"dnflocal/internal/gamewire"
)

// Tracks native client HUD membership independently of persistent combat stats.
// Repeated actor rebuilds never add the four-stat bonus on top of itself.
type guildGuardianHUD567 struct {
	role int64
	buff uint32
}

func (s *guildGuardianHUD567) sync(role int64, buff uint32, force bool, send func(byte, uint16, []byte) error) error {
	if s.role != role {
		s.role = role
		s.buff = 0
	}
	if s.buff != 0 && s.buff != buff {
		b, e := gamewire.GuildGuardianBuffRemove567(s.buff)
		if e != nil {
			return e
		}
		if e = send(0, 474, b); e != nil {
			return e
		}
		s.buff = 0
	}
	if buff != 0 && (s.buff != buff || force) {
		b, e := gamewire.GuildGuardianBuffAdd567(buff)
		if e != nil {
			return e
		}
		if e = send(0, 473, b); e != nil {
			return e
		}
		s.buff = buff
	}
	return nil
}
