package main

import (
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Previous saves can have a complete VP build but no C1532 history.
// Only suppress hints for the selected skills of a fully allocated build.
// Never modify the database counters, add a rank or fill the other page.
func skillGuideSnapshotCN(store *characters.Store, role int64, options [2]characters.SkillOptions) ([]byte, error) {
	counts, err := store.SkillGuides(context.Background(), role)
	if err != nil {
		return nil, err
	}
	for _, page := range options {
		if page.Points != 0 || len(page.Enhancement) != 21 || len(page.Evolution) != 40 {
			continue
		}
		ids := make(map[uint16]bool, 8)
		complete := true
		for _, list := range []struct {
			data  []byte
			width int
		}{{page.Enhancement, 7}, {page.Evolution, 8}} {
			seen := map[uint16]bool{}
			for i := 0; i < len(list.data); i += list.width {
				id := binary.LittleEndian.Uint16(list.data[i:])
				choice := binary.LittleEndian.Uint32(list.data[i+2:])
				third := store.SkillEnhancement567Enabled() && list.width == 7 && choice == 3 && list.data[i+6] == 0
				if id == 0 || seen[id] || (choice != 1 && choice != 2 && !third) {
					complete = false
					break
				}
				seen[id], ids[id] = true, true
			}
		}
		if !complete {
			continue
		}
		additional := 0
		for id := range ids {
			if counts[id] == 0 {
				additional++
			}
		}
		if len(counts)+additional > 255 {
			continue
		}
		for id := range ids {
			counts[id] = 5
		}
	}
	return gamewire.SkillGuideSnapshotCN(counts)
}

// Commands are serialized per connection. Reinitialize on every successful
// character selection. Keep the last 256 C1532 receipts, as in CN110.
type skillGuideSession struct {
	role  int64
	seen  map[uint16]string
	order [256]uint16
	next  byte
}

func (s *skillGuideSession) handle(store *characters.Store, role int64, op, seq uint16, body []byte) ([]gamewire.RaidPacket, error) {
	if role <= 0 || store == nil {
		return nil, fmt.Errorf("skill preference without selected character")
	}
	switch op {
	case 2178, 2348:
		// Auto preset upload and auto chain reset are acknowledgments.
		// Only C29 can commit learned ranks or consume SP/VP.
		if len(body) > 65536 {
			return nil, fmt.Errorf("oversized skill preference")
		}
		return []gamewire.RaidPacket{{Kind: 1, ID: op, Body: []byte{1}}}, nil
	case 1532:
		changes, err := gamewire.DecodeSkillGuidesCN(body)
		if err != nil {
			return nil, err
		}
		if s.role != role {
			*s = skillGuideSession{role: role, seen: map[uint16]string{}}
		}
		if old, ok := s.seen[seq]; ok {
			if old != string(body) {
				return nil, fmt.Errorf("conflicting skill guide replay")
			}
			return nil, nil
		}
		if err := store.RecordSkillGuides(context.Background(), role, changes); err != nil {
			return nil, err
		}
		if len(s.seen) == len(s.order) {
			delete(s.seen, s.order[s.next])
		}
		s.order[s.next] = seq
		s.next++
		s.seen[seq] = string(body)
		return nil, nil
	default:
		return nil, fmt.Errorf("unexpected skill preference C%d", op)
	}
}
