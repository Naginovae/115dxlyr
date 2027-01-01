package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"
)

// ConquestState describes a single snapshot. Phase 1 prepares the party,
// 2 plays, 3 clears, 5 rewards or abandons, and 14 closes. Outcome is 0
// while active, 1 for a clear, or 2 for a failure. The different boards
// use different clocks. Deadline and BossDeadline are Unix seconds.
type ConquestState struct {
	Content                                     uint16
	Phase, Outcome                              uint32
	RemainingSeconds, RemainingCoins, CoinsUsed uint32
	Deadline                                    int64
	Floor, Dungeon, Rotation                    uint32
	Cleared                                     [][2]byte

	// Moon Lake
	Named                  []ConquestNamed
	Zermio                 *[2]int32
	ZermioKilled           bool
	ZermioHP               uint64
	TroopScore, FeverScore uint32

	// Azure Main
	KrakenValue uint64

	// Temple of Death
	MajorKilled                                      [7]bool
	SubDeadline, VeroroState, MoraleLevel, MoraleExp uint32
	Temple                                           ConquestTemple

	// Nightmare
	TimeMS                                                        uint32
	KillScore, TimePenalty, HitPenalty, PotionPenalty, DiePenalty int32
	Retreated                                                     bool

	// Zodiac Library
	BossDeadline         uint32
	SavePoint            byte
	Buffs                [4]uint32
	BuffActive           [4]bool
	NamedMonsters        [3]uint32
	NamedKilled          [3]bool
	Crossroads           [2]uint32
	TimeAttackFailed     bool
	RushGauge, RushAlert uint32

	// Apostate Castle
	KeyGauge         uint16
	BuffPattern      int32
	HiddenNamedAlive bool

	// Final Trial. No selection is group 2, index -1.
	ClearedFloors, NormalTrial, SpecialTrial, SelectedGroup, SelectedIndex int32
}

type ConquestNamed struct {
	X, Y   int32
	Killed bool
}

func conquestFlag(on bool) byte {
	if on {
		return 1
	}
	return 0
}

func (s ConquestState) Packets() ([]RaidPacket, error) {
	r, ok := conquestByContent(uint64(s.Content))
	if !ok || s.Deadline < 0 || s.Phase > 14 || s.Outcome > 2 {
		return nil, fmt.Errorf("invalid conquest state %d/%d/%d", s.Content, s.Phase, s.Outcome)
	}
	put16, put32, put64 := binary.LittleEndian.PutUint16, binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint64
	b := make([]byte, r.length)
	put32(b, s.Phase)
	put32(b[4:], s.Outcome)
	state := RaidPacket{0, r.notice, b}
	switch s.Content {
	case 33:
		put64(b[8:], uint64(s.TimeMS/1000))
		put32(b[16:], s.CoinsUsed)
	case 24:
		if len(s.Named) > 4 || s.CoinsUsed > math.MaxUint8 {
			return nil, fmt.Errorf("invalid Moon Lake slots or coins")
		}
		put64(b[8:], uint64(s.Deadline))
		b[16] = byte(s.CoinsUsed)
		put32(b[29:], s.Floor)
		// The gatekeeper is only present on floor zero. A missing
		// marker is (-1,-1), not the valid map coordinate (0,0).
		for i := 33; i < 77; i++ {
			b[i] = 0xff
		}
		if s.Floor == 0 {
			put32(b[33:], 0)
			put32(b[37:], 4)
		}
		for i, m := range s.Named {
			off := 41 + 9*i
			put32(b[off:], uint32(m.X))
			put32(b[off+4:], uint32(m.Y))
			if m.Killed {
				b[off+8] = 0
			}
		}
		z := [2]int32{-1, -1}
		if s.Zermio != nil {
			z = *s.Zermio
		}
		put32(b[97:], uint32(z[0]))
		put32(b[101:], uint32(z[1]))
		b[105] = conquestFlag(s.ZermioKilled)
		put64(b[106:], s.ZermioHP)
		put32(b[114:], s.TroopScore)
		put32(b[118:], s.FeverScore)
	case 25:
		if s.CoinsUsed > math.MaxInt16 {
			return nil, fmt.Errorf("Azure coin count overflow")
		}
		put32(b[9:], s.RemainingSeconds)
		put64(b[22:], s.KrakenValue)
		put16(b[30:], uint16(s.CoinsUsed))
		put32(b[32:], s.RemainingCoins)
		if err := s.putCleared(b[36:], 0); err != nil {
			return nil, err
		}
	case 26:
		return s.templePackets(state)
	case 31, 32:
		ms := uint64(s.TimeMS)
		if ms == 0 {
			ms = uint64(s.RemainingSeconds) * 1000
		}
		if ms > math.MaxInt32 || uint64(s.RemainingCoins)+uint64(s.CoinsUsed) > math.MaxUint32 {
			return nil, fmt.Errorf("nightmare timer or coins overflow")
		}
		put32(b[8:], uint32(ms))
		if s.Content == 31 {
			put32(b[24:], s.RemainingCoins)
			put32(b[28:], s.RemainingCoins+s.CoinsUsed)
			slot := binary.LittleEndian.AppendUint32(nil, s.Rotation)
			return []RaidPacket{{0, 2694, slot}, state}, nil
		}
		put32(b[28:], uint32(s.DiePenalty))
		retry := conquestFlag(s.Phase == 2 && !s.Retreated)
		out := []RaidPacket{s.NightmareScore(), {0, 2701, []byte{retry}}, state}
		if s.Phase == 3 && s.Outcome == 1 {
			result := s.NightmareScore()
			result.ID = 2700
			out = append(out, result)
		}
		return out, nil
	case 35:
		put32(b[8:], s.RemainingSeconds)
		put32(b[12:], s.RemainingCoins)
		put32(b[16:], s.CoinsUsed)
		put32(b[20:], s.BossDeadline)
		b[24] = s.SavePoint
		for i, buff := range s.Buffs {
			put32(b[25+i*4:], buff)
			b[41+i] = conquestFlag(s.BuffActive[i])
		}
		for i, id := range s.NamedMonsters {
			put32(b[45+4*i:], id)
			b[57+i] = conquestFlag(s.NamedKilled[i])
		}
		put32(b[60:], s.Crossroads[0])
		put32(b[64:], s.Crossroads[1])
		b[68] = conquestFlag(s.TimeAttackFailed)
		put32(b[69:], s.RushGauge)
		put32(b[73:], s.RushAlert)
	case 36:
		if s.RemainingCoins > math.MaxUint16 || s.CoinsUsed > math.MaxUint16 {
			return nil, fmt.Errorf("Apostate coin count overflow")
		}
		put32(b[8:], s.RemainingSeconds)
		put16(b[24:], uint16(s.RemainingCoins))
		put16(b[26:], uint16(s.CoinsUsed))
		put16(b[28:], s.KeyGauge)
		put32(b[30:], uint32(s.BuffPattern))
		b[34] = conquestFlag(s.HiddenNamedAlive)
		if err := s.putCleared(b[35:], 2); err != nil {
			return nil, err
		}
	case 37:
		if s.ClearedFloors < 0 || s.SelectedGroup < 0 || s.SelectedGroup > 2 || s.SelectedIndex < -1 {
			return nil, fmt.Errorf("invalid Final Trial selection")
		}
		put64(b[8:], uint64(s.Deadline))
		put32(b[16:], uint32(s.ClearedFloors))
		put32(b[32:], s.RemainingCoins)
		put32(b[36:], s.Rotation)
		put32(b[40:], uint32(s.NormalTrial))
		put32(b[44:], uint32(s.SpecialTrial))
		put32(b[48:], uint32(s.SelectedGroup))
		put32(b[52:], uint32(s.SelectedIndex))
	}
	return []RaidPacket{state}, nil
}

// N2621 pads with (0,0), whereas N2838 expects (0,2) after the last room.
func (s ConquestState) putCleared(b []byte, emptyY byte) error {
	if len(s.Cleared) > len(b)/8 {
		return fmt.Errorf("too many cleared rooms for conquest %d", s.Content)
	}
	seen := make(map[[2]byte]bool, len(s.Cleared))
	for i, xy := range s.Cleared {
		if seen[xy] || xy == [2]byte{} {
			return fmt.Errorf("invalid cleared room %v for conquest %d", xy, s.Content)
		}
		seen[xy] = true
		b[8*i], b[8*i+4] = xy[0], xy[1]
	}
	for i := 8 * len(s.Cleared); i < len(b); i += 8 {
		b[i+4] = emptyY
	}
	return nil
}

func (s ConquestState) NightmareScore() RaidPacket {
	b := make([]byte, 24)
	binary.LittleEndian.PutUint32(b, s.Rotation) // N2698/N2700 carry rotation slot, not dungeon template
	for i, n := range [...]int32{s.KillScore, s.TimePenalty, s.HitPenalty, s.PotionPenalty, s.DiePenalty} {
		binary.LittleEndian.PutUint32(b[4+4*i:], uint32(n))
	}
	return RaidPacket{0, 2698, b}
}
