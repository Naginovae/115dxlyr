package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"time"
)

// Old native verified widths; current route is opt-in until actual client acceptance.
func DreamTown567(records []characters.DreamFloorRecord567, active *characters.DreamRun567) []byte {
	b := make([]byte, 279)
	var score uint64
	next := uint32(1)
	m := map[uint32]characters.DreamFloorRecord567{}
	for _, v := range records {
		m[v.Floor] = v
	}
	for i := 0; i < 10; i++ {
		id := uint32(i + 1)
		v := m[id]
		off := 12 + 13*i
		if v.Cleared {
			b[off] = 1
			score += v.Score
			binary.LittleEndian.PutUint64(b[off+5:], v.Score)
		}
		progress := v.Progress
		if active != nil && active.Floor == id {
			progress = max(progress, active.Progress)
		}
		binary.LittleEndian.PutUint32(b[off+1:], min(10000, progress*100))
		if v.Cleared && id >= next {
			next = min(10, id+1)
		}
	}
	binary.LittleEndian.PutUint64(b, score)
	binary.LittleEndian.PutUint32(b[8:], next)
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint32(b[207+9*i+1:], 0xffffffff)
	}
	return b
}
func DreamState567(r characters.DreamRun567, now time.Time) []byte {
	b := make([]byte, 21)
	binary.LittleEndian.PutUint32(b, r.Phase)
	if r.Phase == 3 {
		binary.LittleEndian.PutUint32(b[4:], 1)
	} else if r.Phase == 5 {
		binary.LittleEndian.PutUint32(b[4:], 2)
	}
	if r.Phase == 2 && !r.Retreated {
		b[8] = 1
	}
	elapsed := int64(r.Elapsed)
	if r.Phase == 2 {
		elapsed = max(0, int64(now.Sub(r.Ready)/time.Second))
	}
	binary.LittleEndian.PutUint64(b[9:], uint64(elapsed))
	binary.LittleEndian.PutUint32(b[17:], r.Coins)
	return b
}
func DreamMilestones567(progress uint32) []byte {
	b := make([]byte, 40)
	for i := uint32(0); i < 10; i++ {
		v := uint32(0xffffffff)
		if i < min(10, progress/10) {
			v = i
		}
		binary.LittleEndian.PutUint32(b[i*4:], v)
	}
	return b
}
func DreamResult567(r characters.DreamRun567) []byte {
	b := make([]byte, 152)
	binary.LittleEndian.PutUint32(b, r.Floor)
	binary.LittleEndian.PutUint32(b[4:], r.Elapsed)
	binary.LittleEndian.PutUint64(b[144:], r.Score)
	return b
}

type DreamHP567 struct {
	Flag           byte
	Monster, Phase uint32
	MaxHP, HP      int64
}

func DecodeDreamHP567(b []byte) (DreamHP567, error) {
	if len(b) < 25 || len(b) > 48 {
		return DreamHP567{}, fmt.Errorf("dream HP extent")
	}
	x := DreamHP567{b[0], binary.LittleEndian.Uint32(b[1:]), binary.LittleEndian.Uint32(b[5:]), int64(binary.LittleEndian.Uint64(b[9:])), int64(binary.LittleEndian.Uint64(b[17:]))}
	if x.HP < 0 || x.MaxHP <= 0 || x.HP > x.MaxHP {
		return DreamHP567{}, fmt.Errorf("dream HP range")
	}
	return x, nil
}
