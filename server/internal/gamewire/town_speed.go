package gamewire

import (
	"bytes"
	"encoding/binary"
	"math"
)

// WithTownSpeed565 modifies only the local actor's outgoing move-speed
// scalar, never the actor template used for the next refresh/dungeon.
// PackedStats places it after the inventory limit and two regen speeds.
func WithTownSpeed565(body []byte, actor uint16, percent uint32) ([]byte, bool) {
	if percent == 0 || !IsEntry565ActorDetail(body) || binary.LittleEndian.Uint16(body[257:]) != actor {
		return body, false
	}
	const offset = actorDetail565CombatLengthOffset + 4 + 70
	speed := binary.LittleEndian.Uint32(body[offset:])
	if speed == 0 || percent > 100 {
		return body, false
	}
	next := uint64(speed) * uint64(100+percent) / 100
	if next > math.MaxUint32 {
		return body, false
	}
	out := bytes.Clone(body)
	binary.LittleEndian.PutUint32(out[offset:], uint32(next))
	return out, true
}
