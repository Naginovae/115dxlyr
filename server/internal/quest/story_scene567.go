package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
)

func (s *Session) story21029State() (bool, uint32, error) {
	if s == nil || s.Catalog == nil || s.Store == nil || s.World == nil || s.World.Transient || s.Role.ID <= 0 || s.World.Role.ID != s.Role.ID || s.Role.Mode != characters.CharacterModeOrdinary || s.Role.Level < 22 || !s.Catalog.Quests[catalog.Story21029Quest].Story21029Active() || s.World.Position.Town != 39 || s.World.Position.Area != 1 {
		return false, 0, nil
	}
	a, e := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if e != nil {
		return false, 0, e
	}
	pre, accepted := false, false
	var remaining uint32
	for _, q := range a {
		if q.ID == 3192 && q.Status == "completed" {
			pre = true
		}
		if q.ID == catalog.Story21029Quest && q.Status == "accepted" {
			accepted = true
			remaining = q.Remaining
		}
	}
	return pre && accepted, remaining, nil
}

func (s *Session) Story21029Pending() (bool, error) {
	active, remaining, e := s.story21029State()
	return active && remaining > 0, e
}

// Only channel's exact scene observer may call this after C1417 on a loaded
// scene. An arbitrary C33 routed to Handle remains unsupported.
func (s *Session) ConfirmStory21029(body []byte) ([]Packet, error) {
	q, e := gamewire.QuestID(33, body)
	if e != nil || q != catalog.Story21029Quest || len(body) != 16 || binary.LittleEndian.Uint32(body[4:]) != 0 || body[8] != 0 {
		return nil, fmt.Errorf("invalid 21029 callback")
	}
	active, remaining, e := s.story21029State()
	if e != nil || !active {
		return nil, fmt.Errorf("no pending 21029")
	}
	if remaining > 0 {
		if e = s.Store.ProgressQuest(context.Background(), s.Role.ID, q, s.Catalog.Source.Checksum); e != nil {
			return nil, e
		}
	}
	ack := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16([]byte{1}, q), 0)
	out := []Packet{{"story_cinematic_confirmed", 1, 33, append(ack, make([]byte, 9)...)}}
	refresh, e := s.Refresh()
	return append(out, refresh...), e
}
