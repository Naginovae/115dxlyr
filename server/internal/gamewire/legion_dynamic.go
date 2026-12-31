package gamewire

import (
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
)

// LegionDynamicMonsters builds the CN N2194 event spawn after N30.
// Keep the same per-room entity allocation as the C39 and C117 handlers.
// A position of -1 selects an event spawn point from the map.
func LegionDynamicMonsters(room catalog.Room) ([]byte, error) {
	if room.DynamicBoss == 0 || len(room.Monsters) == 0 || len(room.Monsters) > 255 || len(room.AICharacters) > 0 {
		return nil, fmt.Errorf("invalid dynamic legion roster for %d", room.ID)
	}
	body := make([]byte, 1+33*len(room.Monsters))
	body[0] = byte(len(room.Monsters))
	var targets int
	for i, mon := range room.Monsters {
		if mon.Row != uint32(i) || mon.Template == 0 || mon.Level == 0 || mon.Rank != 3 || mon.Team != 100 {
			return nil, fmt.Errorf("invalid dynamic actor %d for %d", i, room.ID)
		}
		if mon.Template == room.DynamicBoss {
			targets++
		}
		row := body[1+33*i:]
		row[0], row[1] = 0xff, 0xff
		binary.LittleEndian.PutUint32(row[2:], 4096+mon.Row)
		binary.LittleEndian.PutUint32(row[6:], mon.Template)
		row[10], row[11] = mon.Level, mon.Rank
		binary.LittleEndian.PutUint32(row[13:], mon.Team)
		for _, off := range []int{17, 21, 25} {
			binary.LittleEndian.PutUint32(row[off:], 0xffffffff)
		}
	}
	if targets != 1 {
		return nil, fmt.Errorf("dynamic legion boss count %d for %d", targets, room.ID)
	}
	return body, nil
}
