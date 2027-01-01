package gamewire

import (
	"encoding/binary"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

// WithOathSeason567 runs before ActorBasic567 expands the common profile.
// The season level immediately precedes the 124-byte emblem block in the
// consumed entity tail, not at len(body)-128 in the padded Go template.
func WithOathSeason567(body []byte, season catalog.OathSeason567) ([]byte, error) {
	return WithOathXP567(body, season, 0)
}

func WithOathXP567(body []byte, season catalog.OathSeason567, xp uint32) ([]byte, error) {
	emblem, err := ActorEmblemOffset567(body)
	if err != nil {
		return nil, err
	}
	nameBytes := int(binary.LittleEndian.Uint32(body[185:]))
	level := season.Level(body[189+nameBytes+2], xp)
	out := append([]byte(nil), body...)
	if xp != 0 || binary.LittleEndian.Uint32(out[emblem-4:]) == 0 {
		binary.LittleEndian.PutUint32(out[emblem-4:], level)
	}
	return out, nil
}

// OathSeasonEntry567 initializes the two independent empty lists before the
// first mode-0 actor, following Cn115Season.SendAsync. Equipped items from
// mail and the slot-49 selection must not be treated as season claims.
func OathSeasonEntry567(season catalog.OathSeason567, level byte) []RaidPacket {
	return OathProgressEntry567(season, level, characters.OathProgress567{})
}

func OathProgressEntry567(season catalog.OathSeason567, level byte, state characters.OathProgress567) []RaidPacket {
	if season.InitialLevel(level) == 0 {
		return nil
	}
	weekly := make([]byte, 12+28*len(state.Week))
	binary.LittleEndian.PutUint32(weekly, uint32(len(state.Week)))
	for i, row := range state.Week {
		// Keep the notification/level-up markers zero on a full snapshot.
		r := weekly[4+28*i:]
		binary.LittleEndian.PutUint32(r[4:], row.Source)
		sourceType := row.SourceType
		if sourceType == 0 {
			sourceType = 6
		}
		binary.LittleEndian.PutUint32(r[8:], sourceType)
		r[24] = row.ClientSource
		binary.LittleEndian.PutUint32(r[12:], row.Count)
		binary.LittleEndian.PutUint32(r[16:], row.XP)
	}
	binary.LittleEndian.PutUint32(weekly[len(weekly)-8:], state.XP)
	binary.LittleEndian.PutUint32(weekly[len(weekly)-4:], state.Claimed)
	return []RaidPacket{
		{Kind: 0, ID: 2852, Body: OathHistoryBody567(state.History)}, // current native count and rows
		{Kind: 0, ID: 2798, Body: weekly},
	}
}
