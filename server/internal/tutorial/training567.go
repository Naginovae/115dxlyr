package tutorial

import (
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
)

func NewTraining567(d catalog.Dungeon, actor uint16) (*Session, error) {
	if !d.NoFatigue || !d.NoExperience || len(d.Rooms) == 0 {
		return nil, fmt.Errorf("invalid training definition")
	}
	s, e := NewQuestDungeon(d, actor)
	if e != nil {
		return nil, e
	}
	s.Training = true
	s.Gate = false
	return s, nil
}
func (s *Session) trainingHandle(id uint16, b []byte) ([]Packet, error) {
	switch id {
	case 15:
		if s.Active || len(b) != 8 || binary.LittleEndian.Uint32(b) != s.Dungeon.ID || binary.LittleEndian.Uint32(b[4:]) != 0 {
			return nil, fmt.Errorf("invalid training gate")
		}
		s.Gate = true
		n := make([]byte, 45)
		n[21] = 1
		return []Packet{{"training_gate_ack", 1, 15, []byte{1}}, {"training_preparation", 0, 27, n}}, nil
	case 16:
		if !s.Gate || s.Active || len(b) != 32 || binary.LittleEndian.Uint32(b) != s.Dungeon.ID {
			return nil, fmt.Errorf("invalid training admission")
		}
		for i, v := range b[4:] {
			expected := byte(0)
			switch i + 4 {
			case 8:
				expected = 1
			case 9, 10:
				expected = 255
			}
			if v != expected {
				return nil, fmt.Errorf("training admission option %d", i+4)
			}
		}
		p, e := s.Start()
		if e != nil {
			return nil, e
		}
		return append([]Packet{{"training_select_ack", 1, 16, []byte{1}}}, p...), nil
	case 45:
		if !s.Active || !s.Loaded || len(b) != 128 || b[10] != 0 || len(s.Dungeon.Rooms) != 3 {
			return nil, fmt.Errorf("invalid training warp")
		}
		return s.moveRoom(b[0], b[1], true)
	}
	return nil, fmt.Errorf("unexpected training command")
}
