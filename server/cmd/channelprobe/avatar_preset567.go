package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"time"
)

func avatarPresetWearable(role characters.Role, job string, it characters.Item) bool {
	if itemByTemplate == nil {
		return false
	}
	d, ok := itemByTemplate(it.Template)
	if !ok || int32(role.Level) < d.MinimumLevel {
		return false
	}
	tokens := catalog.SectionTokens(d.Source, "[usable job]")
	var jobs []string
	for _, t := range tokens {
		if t.Type == 6 {
			jobs = append(jobs, t.Text)
		}
	}
	if len(jobs) > 0 {
		allowed := false
		for _, j := range jobs {
			if j == "[all]" || j == job {
				allowed = true
			}
		}
		if !allowed {
			return false
		}
	}
	if !permanentItems && len(it.State) == 212 {
		expiry := binary.LittleEndian.Uint32(it.State[56:])
		if expiry != 0 && expiry != ^uint32(0) && int64(expiry) <= time.Now().Unix() {
			return false
		}
	}
	return true
}
func avatarPresetSnapshot(s *characters.Store, role int64, st characters.AvatarPresetState567, page *byte) ([]byte, error) {
	items, e := s.Items(context.Background(), role)
	if e != nil {
		return nil, e
	}
	sockets, e := s.AvatarPresetSockets567(context.Background(), role)
	if e != nil {
		return nil, e
	}
	return gamewire.AvatarPresetSnapshot567(st, items, page, sockets)
}
