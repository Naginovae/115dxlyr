package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Stages are in play order. Index is the script index and need not equal
// the phase in the run (notably after a weekly rotation).
type LegionStage struct {
	Index   byte
	Status  int32
	Dungeon uint32
}

type LegionOffer struct {
	ID, Fixed, Value, Grade int16
}

// Choice is the selected slot or 255. Status, Outcome and Phase are the
// native UI fields, independent of the combat state kept by the caller.
type LegionState struct {
	Content                          uint16
	Phase, Status, Outcome           int32
	Choice                           byte
	Stages                           []LegionStage
	Offers, History                  []LegionOffer
	Retries, Reselections            uint16
	Submode                          byte
	VenusEarlyEnd                    bool
	RelicMask                        uint32
	Role                             uint32
	ReentryGeneration                uint16
	PhaseMarks                       [6]uint32
	ClearMilliseconds                [6]uint64
	FirstBossEnteredAt               uint32
	ApocalypseGateKnown              bool
	ApocalypseGateOpen               [4]byte
	ApocalypseClosed, ApocalypseFlow byte
}

func LegionClosedPacket(content uint16) RaidPacket {
	s := LegionState{Content: content, Phase: -1, Outcome: 4, Choice: 255}
	if content >= 104 {
		s.Status = 14
	}
	p, _ := s.Packet()
	return p
}

func (s LegionState) Packet() (RaidPacket, error) {
	reg := legionByContent(s.Content)
	if reg.content == 0 {
		return RaidPacket{}, fmt.Errorf("unknown legion content %d", s.Content)
	}
	closed := s.Outcome == 4
	countdown := s.Status == 1
	if closed || countdown {
		s.Choice, s.Phase = 255, -1
		s.Stages, s.Offers, s.History = nil, nil, nil
	} else if s.Status == 6 || (s.Content <= 104 && s.Outcome == 1) || (s.Content == 104 && s.Outcome == 3) {
		s.Choice = 255
	}
	if len(s.Stages) > reg.stages || len(s.Offers) > reg.offers || len(s.History) > 3 ||
		s.Phase < -1 || s.Phase >= int32(reg.stages) {
		return RaidPacket{}, fmt.Errorf("invalid legion %d phase or state extent", s.Content)
	}
	if (s.Content == 106 && s.RelicMask > 127) || (s.Content == 107 && s.Role > 2) {
		return RaidPacket{}, fmt.Errorf("invalid legion %d relics or role", s.Content)
	}

	packet := RaidPacket{0, reg.notification, make([]byte, reg.length)}
	b := packet.Body
	put16, put32 := binary.LittleEndian.PutUint16, binary.LittleEndian.PutUint32
	if s.Content == 107 {
		put16(b, 107)
		b = b[2:]
	}
	prefix := uint16(65535)
	if s.Content == 101 && !countdown && !closed {
		prefix = s.Retries
	} else if s.Content == 107 && !closed {
		prefix = s.ReentryGeneration
	}
	put16(b, prefix)
	offset := 2
	if s.Content != 105 {
		b[2] = s.Choice
		offset++
	}
	put32(b[offset:], uint32(s.Status))
	put32(b[offset+4:], uint32(s.Outcome))
	put32(b[offset+8:], uint32(s.Phase))
	if closed {
		put32(b[offset+12:], ^uint32(0))
	} else if s.Content < 106 {
		put32(b[offset+12:], 1)
	}
	switch s.Content {
	case 101:
		s.writeStages(b[19:], reg.stages)
		writeLegionOffers(b[51:], s.Offers, true)
		put16(b[77:], s.Reselections)
	case 102:
		put32(b[19:], ^uint32(0))
		s.writeStages(b[23:], reg.stages)
		writeLegionOffers(b[63:], s.Offers, false)
		put16(b[105:], s.Reselections)
	case 103:
		put32(b[19:], ^uint32(0))
		s.writeStages(b[23:], reg.stages)
		writeLegionOffers(b[59:], s.History, false)
		writeLegionOffers(b[89:], s.Offers, false)
		put16(b[131:], s.Reselections)
	case 104:
		s.writeStages(b[19:], reg.stages)
		writeLegionOffers(b[55:], s.History, false)
		writeLegionOffers(b[85:], s.Offers, false)
		put16(b[117:], s.Reselections)
	case 105:
		s.writeStages(b[18:], reg.stages)
	case 106:
		put32(b[19:], ^uint32(0))
		s.writeStages(b[23:], reg.stages)
		put32(b[77:], s.RelicMask)
		if s.VenusEarlyEnd && s.Outcome == 3 {
			b[81] = 1
		}
		b[85] = max(1, s.Submode)
	case 107:
		put32(b[23:], 107)
		if closed {
			put32(b[23:], ^uint32(0))
		}
		s.writeStages(b[27:], reg.stages)
		put32(b[99:], ^uint32(0))
		put32(b[107:], s.Role)
		if s.ApocalypseGateKnown {
			for i, v := range s.ApocalypseGateOpen {
				if v > 1 {
					return RaidPacket{}, fmt.Errorf("invalid Apocalypse gate flag")
				}
				b[123+i] = v
			}
		} else if (s.Choice == 1 || s.Choice == 2) && s.Phase >= 1 {
			// The catalog has no compiled gate schedule for shortcuts.
			// Only advertise the ordinary forward gate on the expert board.
			b[123] = 1
		} else {
			copy(b[123:], []byte{1, 1, 1, 1})
		}
		for i, mark := range s.PhaseMarks {
			put32(b[128+4*i:], mark)
			binary.LittleEndian.PutUint64(b[152+8*i:], s.ClearMilliseconds[i])
		}
		put32(b[200:], s.FirstBossEnteredAt)
	}
	return packet, nil
}

func (s LegionState) writeStages(b []byte, slots int) {
	put := binary.LittleEndian.PutUint32
	for i := 0; i < slots; i++ {
		idx, status, dungeon := ^uint32(0), ^uint32(0), ^uint32(0)
		if i < len(s.Stages) {
			stage := s.Stages[i]
			idx, status = uint32(stage.Index), uint32(stage.Status)
			if s.Content >= 104 {
				dungeon = stage.Dungeon
			}
		}
		put(b[4:], status)
		if s.Content <= 102 {
			put(b, idx)
			b = b[8:]
		} else {
			// From Dusky onwards the index is one byte followed by padding.
			b[0] = byte(idx)
			put(b[8:], dungeon)
			b = b[12:]
		}
	}
}

func writeLegionOffers(b []byte, offers []LegionOffer, ispins bool) {
	put := binary.LittleEndian.PutUint16
	for _, offer := range offers {
		put(b, uint16(offer.ID))
		if !ispins {
			put(b[2:], uint16(offer.Fixed))
			b = b[2:]
		}
		put(b[2:], uint16(offer.Value))
		put(b[4:], uint16(offer.Grade))
		b = b[8:]
	}
}
