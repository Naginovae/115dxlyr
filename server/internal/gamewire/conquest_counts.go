package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Each weekly panel reads two different counters. N537 tracks entries for
// one map. N1726 carries shared rewards and a second list of exhausted maps.
type ConquestCounter struct {
	Dungeon             uint32
	Used, Left, Rewards byte
}

func ConquestCountPackets(rows []ConquestCounter) ([]RaidPacket, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	if len(rows) > 255 {
		return nil, fmt.Errorf("too many conquest counters")
	}
	first := []byte{byte(len(rows))}
	exhausted := []byte{0}
	seen := map[uint32]bool{}
	out := make([]RaidPacket, 1, 1+len(rows))
	for _, r := range rows {
		if r.Dungeon == 0 || seen[r.Dungeon] || int(r.Left)+int(r.Used) == 0 || int(r.Left)+int(r.Used) > 255 {
			return nil, fmt.Errorf("invalid conquest counter %d", r.Dungeon)
		}
		seen[r.Dungeon] = true
		first = binary.LittleEndian.AppendUint32(first, r.Dungeon)
		first = append(first, r.Rewards)
		if r.Left == 0 {
			exhausted[0]++
			exhausted = binary.LittleEndian.AppendUint32(exhausted, r.Dungeon)
			exhausted = append(exhausted, r.Used)
		}
		entry := make([]byte, 8)
		binary.LittleEndian.PutUint32(entry, r.Dungeon)
		entry[5] = r.Left
		out = append(out, RaidPacket{ID: 537, Body: entry})
	}
	body := append(first, exhausted...)
	body = append(body, make([]byte, (-len(body))&7)...)
	out[0] = RaidPacket{ID: 1726, Body: body}
	return out, nil
}

// The skill pages follow variable equipment. The tail has a fixed padded
// capacity and a one-byte pet level before the dungeon count. Only write
// into the existing padding of a fresh actor packet. N537 remains available
// even on unusually large skill layouts without enough inline space.
func SetActorConquestCounts565(body []byte, rows []ConquestCounter) bool {
	if !IsEntry565ActorDetail(body) || len(rows) == 0 || len(rows) > 255 {
		return false
	}
	tail := body[len(body)-actorDetail565TailCapacity:]
	cursor := 20
	for page := 0; page < 2; page++ {
		if cursor >= len(tail) {
			return false
		}
		cursor += 1 + 3*int(tail[cursor]) + 53
	}
	cursor++ // pet
	size := 8 * len(rows)
	if cursor+1+size+19 > len(tail) || tail[cursor] != 0 {
		return false
	}
	cursor++
	for _, v := range tail[cursor+19 : cursor+19+size] {
		if v != 0 {
			return false
		}
	}
	copy(tail[cursor+size:cursor+size+19], tail[cursor:cursor+19])
	tail[cursor-1] = byte(len(rows))
	for _, r := range rows {
		binary.LittleEndian.PutUint32(tail[cursor:], r.Dungeon)
		tail[cursor+4], tail[cursor+5], tail[cursor+6], tail[cursor+7] = 0, 0, r.Used, r.Left
		cursor += 8
	}
	return true
}
