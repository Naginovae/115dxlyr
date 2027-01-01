package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"
)

// WithGuildLegacyBaseStats567 is the opt-in projection of the four PVF
// base-stat fields. C# PvfGameContent.CharacterStats and Go PackedStats
// both encode the exact same ordered PVF tags at combat offsets 8,10,12,14:
// physical attack/defense, magical attack/defense. The old implementation
// documents these legacy-named fields as strength/vitality/intelligence/
// spirit respectively, adding 10 scaled units per point. Never modify
// persistent state or equipment, or apply to another role/mode.
func WithGuildLegacyBaseStats567(body []byte, role uint16, bonus int) ([]byte, error) {
	if !IsEntry565ActorDetail(body) || binary.LittleEndian.Uint16(body[257:259]) != role || bonus < 0 || bonus > 10000 {
		return nil, fmt.Errorf("unsupported guild base-stat projection")
	}
	out := append([]byte(nil), body...)
	for _, field := range []int{8, 10, 12, 14} {
		at := actorDetail565CombatLengthOffset + 4 + field
		before := int(binary.LittleEndian.Uint16(out[at:]))
		binary.LittleEndian.PutUint16(out[at:], uint16(min(math.MaxUint16, before+10*bonus)))
	}
	return out, nil
}

// Guardian buff ID is sourced from the matching PVF StoneBuff table. The
// established CN N473 carries count, template, and three zero uint32 fields;
// N474 explicitly removes the same icon. Combat projection remains separate.
func GuildGuardianBuffAdd567(id uint32) ([]byte, error) {
	if id < 1276 || id > 1280 {
		return nil, fmt.Errorf("unsupported guild guardian buff %d", id)
	}
	b := make([]byte, 17)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], id)
	return b, nil
}
func GuildGuardianBuffRemove567(id uint32) ([]byte, error) {
	if id < 1276 || id > 1280 {
		return nil, fmt.Errorf("unsupported guild guardian buff %d", id)
	}
	return binary.LittleEndian.AppendUint32([]byte{1}, id), nil
}

// Native 1281 is the PVF dungeon_one_match dynamic guild trainer effect.
// Its selection comes from N1814, not from invented scalar parameters.
func GuildTrainerMatchBuffAdd567(id uint32) ([]byte, error) {
	if id != 1281 {
		return nil, fmt.Errorf("invalid trainer match buff")
	}
	b := make([]byte, 17)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], id)
	return b, nil
}
func GuildTrainerMatchBuffRemove567(id uint32) ([]byte, error) {
	if id != 1281 {
		return nil, fmt.Errorf("invalid trainer match buff")
	}
	return binary.LittleEndian.AppendUint32([]byte{1}, id), nil
}
