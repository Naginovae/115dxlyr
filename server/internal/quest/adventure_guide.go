package quest

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
)

func (s *Session) finishAdventureGuide(ctx context.Context, d catalog.QuestDefinition, p []byte) ([]Packet, error) {
	// QuestID already checked C34 and the quest number. Only the captured
	// no-choice, automatic finish may bypass the ordinary C31 accept step.
	if uint32(binary.LittleEndian.Uint16(p[2:])) != d.ID ||
		!bytes.Equal(p[4:], []byte{255, 255, 1, 0, 255, 255, 0, 0, 0, 0, 0, 0}) {
		return nil, fmt.Errorf("invalid adventure guide completion")
	}
	if err := s.Store.CompleteAdventureGuide(ctx, s.Role.ID, s.Catalog.Source.Checksum, d); err != nil {
		return nil, err
	}
	reply := gamewire.QuestFinishedCN(uint16(d.ID), 0)
	rows, err := s.visibleStates(ctx)
	if err != nil {
		return nil, err
	}
	return []Packet{
		{"adventure_guide_completed", 1, 34, reply},
		{"quests_completed_restored", 0, 342, gamewire.CompletedQuests(rows)},
		{"quests_available", 0, 21, gamewire.AvailableQuests(s.Role.Level, s.Available(rows))},
	}, nil
}
