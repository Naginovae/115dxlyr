package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/tutorial"
	"encoding/binary"
	"encoding/hex"
	"time"
)

// Read-only diagnostic for the actual Nightmare challenge scene. The native
// C39 begins with an entity u16; neither the old source nor current protocol
// identifies a final boss max-HP field. Keep the opaque bytes explicitly
// opaque; they are not a damage meter or a gameplay admission condition.
type nightmareCombatObservation567 struct {
	scene    *tutorial.Session
	room     uint32
	loadedAt time.Time
}

type nightmareObservedBoss567 struct {
	Actor    uint16 `json:"actor"`
	Template uint32 `json:"template"`
	Level    byte   `json:"level"`
	Rank     byte   `json:"rank"`
	Row      uint32 `json:"source_row"`
	Team     uint32 `json:"team"`
}

func nightmareBossObservation567(m catalog.Monster) nightmareObservedBoss567 {
	return nightmareObservedBoss567{Actor: uint16(4096 + m.Row), Template: m.Template, Level: m.Level, Rank: m.Rank, Row: m.Row, Team: m.Team}
}

// Called ONLY after the real scene handler accepts the request. Duplicate
// C37/C39 or a failed/mismatched request must not change timing or evidence.
// No packet is emitted, no scene field is modified, and no score is set.
func (o *nightmareCombatObservation567) observe(now time.Time, scene *tutorial.Session, role characters.Role, command uint16, body []byte, newDeath bool) map[string]any {
	if scene == nil || !scene.Active || !scene.Raid || scene.Role != role.ID || uint16(role.ID) != scene.Actor || scene.Dungeon.ID != 100004530 && scene.Dungeon.ID != 100004531 {
		return nil
	}
	if command == 45 {
		if o.scene != scene || o.room != scene.Room.ID {
			*o = nightmareCombatObservation567{}
		}
		return nil
	}
	if !scene.Loaded {
		return nil
	}
	base := map[string]any{"role": role.ID, "fame": role.Fame, "dungeon": scene.Dungeon.ID, "map": scene.Room.ID, "difficulty": scene.Dungeon.Difficulty, "player_actor": scene.Actor}
	switch command {
	case 37:
		if o.scene == scene && o.room == scene.Room.ID && !o.loadedAt.IsZero() {
			return nil
		}
		*o = nightmareCombatObservation567{scene: scene, room: scene.Room.ID, loadedAt: now}
		var bosses []nightmareObservedBoss567
		for _, m := range scene.Room.Monsters {
			if m.Rank == 3 {
				bosses = append(bosses, nightmareBossObservation567(m))
			}
		}
		if len(bosses) == 0 {
			return nil
		}
		base["kind"] = "nightmare_boss_room_loaded"
		base["bosses"] = bosses
		return base
	case 39:
		if !newDeath || len(body) < 2 || o.scene != scene || o.room != scene.Room.ID || o.loadedAt.IsZero() || now.Before(o.loadedAt) {
			return nil
		}
		actor := binary.LittleEndian.Uint16(body)
		if actor == scene.Actor || !scene.Dead[actor] {
			return nil
		}
		for _, m := range scene.Room.Monsters {
			b := nightmareBossObservation567(m)
			if b.Rank != 3 || b.Actor != actor {
				continue
			}
			base["kind"] = "nightmare_boss_client_death_report"
			base["boss"] = b
			base["ms_since_room_loaded"] = now.Sub(o.loadedAt).Milliseconds()
			base["c39_plain_bytes"] = len(body)
			// Capture existing observed 104-byte record without assuming meanings
			// for any of the other offsets: first hit and maximum HP remain unknown.
			base["c39_payload_hex"] = hex.EncodeToString(body)
			return base
		}
	}
	return nil
}
