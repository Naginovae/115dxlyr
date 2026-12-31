package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"
)

type ConquestSpawn struct {
	Actor                 uint16
	Template              uint32
	Level, Rank           byte
	SpawnX, SpawnY, Group int32
}

// ConquestSpawnPacket encodes N2194. The room grid, in-room coordinates
// and actor handle all come from the validated scene. Temple summons carry
// a group index in their tail. Library summons leave that field zero.
func ConquestSpawnPacket(x, y byte, actors []ConquestSpawn) (RaidPacket, error) {
	if x > math.MaxInt8 || y > math.MaxInt8 || len(actors) == 0 || len(actors) > math.MaxUint8 {
		return RaidPacket{}, fmt.Errorf("invalid conquest spawn extent")
	}
	put := binary.LittleEndian.PutUint32
	b := make([]byte, 1+33*len(actors))
	b[0] = byte(len(actors))
	seen := make(map[uint16]bool, len(actors))
	for i, a := range actors {
		if seen[a.Actor] || a.Actor == 0 || a.Actor == math.MaxUint16 || a.Template == 0 || a.Level == 0 {
			return RaidPacket{}, fmt.Errorf("invalid conquest spawn actor %d", a.Actor)
		}
		seen[a.Actor] = true
		row := b[1+i*33:]
		row[0], row[1] = x, y
		put(row[2:], uint32(a.Actor))
		put(row[6:], a.Template)
		row[10], row[11] = a.Level, a.Rank
		put(row[13:], 100)
		put(row[17:], uint32(a.SpawnX))
		put(row[21:], uint32(a.SpawnY))
		put(row[25:], uint32(a.Group))
	}
	return RaidPacket{0, 2194, b}, nil
}

type ConquestTempleGroup struct {
	Index    int32
	Monsters []uint32
}

// A room can announce several selectable groups in N2613. The actor
// allocations follow in N2194 only after a group's C2269 is accepted.
func ConquestTempleGroupPacket(x, y byte, groups []ConquestTempleGroup) (RaidPacket, error) {
	if len(groups) > math.MaxUint8 {
		return RaidPacket{}, fmt.Errorf("too many temple groups")
	}
	b := make([]byte, 12)
	b[0], b[4], b[8] = x, y, byte(len(groups))
	seen := make(map[int32]bool, len(groups))
	for _, g := range groups {
		if seen[g.Index] || g.Index < 0 || len(g.Monsters) > math.MaxUint8 {
			return RaidPacket{}, fmt.Errorf("invalid temple group %d", g.Index)
		}
		seen[g.Index] = true
		b = binary.LittleEndian.AppendUint32(b, uint32(g.Index))
		b = binary.LittleEndian.AppendUint32(b, uint32(len(g.Monsters)))
		for _, id := range g.Monsters {
			if id == 0 {
				return RaidPacket{}, fmt.Errorf("invalid temple monster")
			}
			b = binary.LittleEndian.AppendUint32(b, id)
		}
	}
	return RaidPacket{0, 2613, b}, nil
}

type ConquestTempleObject struct {
	X, Y, Type, State int32
}

type ConquestTempleCard struct {
	Effect int32
	Active bool
}

type ConquestTemple struct {
	Bosses, Supports, Bonus []ConquestTempleObject
	CardAction              uint32
	Main, Sub               []ConquestTempleCard
	VeroroElapsed           *uint32
}

func (s ConquestState) templePackets(info RaidPacket) ([]RaidPacket, error) {
	maxCoins := uint64(s.RemainingCoins) + uint64(s.CoinsUsed)
	if maxCoins > math.MaxInt16 || s.Deadline > math.MaxUint32 || s.Floor > 2 || s.MoraleExp > 99 {
		return nil, fmt.Errorf("invalid temple state")
	}
	t := s.Temple
	if len(t.Bosses) > 5 || len(t.Supports) > 3 || len(t.Bonus) > 2 || t.CardAction > 2 || len(t.Main) > 4 || len(t.Sub) > 4 {
		return nil, fmt.Errorf("invalid temple object or card extent")
	}
	put := binary.LittleEndian.PutUint32
	b := info.Body
	put(b[8:], s.Floor)
	put(b[12:], uint32(s.Deadline))
	put(b[20:], s.SubDeadline)
	put(b[24:], s.VeroroState)
	for i, killed := range s.MajorKilled {
		b[28+i] = conquestFlag(killed)
	}
	// The panel subtracts coins used from the limit. Writing the number
	// remaining here would deduct revives twice.
	binary.LittleEndian.PutUint16(b[35:], uint16(maxCoins))
	binary.LittleEndian.PutUint16(b[37:], uint16(s.CoinsUsed))
	b[39] = 5
	level := s.MoraleLevel
	if level == 0 {
		level = 4
	}
	put(b[40:], level)
	put(b[44:], s.MoraleExp)
	for i := uint32(0); i < 3; i++ {
		if i < s.Floor || s.Outcome == 1 {
			b[48+4*i] = 3
		} else if i == s.Floor && s.Phase == 2 && !s.Retreated {
			b[48+4*i] = 1
		}
	}
	card := make([]byte, 44)
	put(card, t.CardAction)
	for offset, slots := range [][]ConquestTempleCard{t.Main, t.Sub} {
		base := 4 + offset*20
		for i := range 4 {
			effect := int32(-1)
			if i < len(slots) {
				effect = slots[i].Effect
				card[base+16+i] = conquestFlag(slots[i].Active)
			}
			put(card[base+4*i:], uint32(effect))
		}
	}
	cards := RaidPacket{0, 2615, card}
	if s.Phase == 1 {
		return []RaidPacket{cards, info}, nil
	}
	objects := make([]byte, 160)
	cursor := 0
	for group, slots := range [][]ConquestTempleObject{t.Bosses, t.Supports, t.Bonus} {
		for i := range [3]int{5, 3, 2}[group] {
			o := ConquestTempleObject{X: -1, Y: -1}
			if group > 0 {
				o.State = 1
			}
			if i < len(slots) {
				o = slots[i]
			}
			for _, field := range [4]int32{o.X, o.Y, o.Type, o.State} {
				put(objects[cursor:], uint32(field))
				cursor += 4
			}
		}
	}
	out := []RaidPacket{info, {0, 2614, objects}, cards}
	if s.Phase == 2 && s.Floor == 0 && t.VeroroElapsed != nil {
		out = append(out, RaidPacket{0, 2616, binary.LittleEndian.AppendUint32(nil, *t.VeroroElapsed)})
	}
	return out, nil
}
