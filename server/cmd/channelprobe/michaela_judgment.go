package main

import (
	"fmt"
	"os"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

// Keep the 56.5.15 board separate from the base catalog used by the other
// four modes. Do not advertise a third tab if its data failed validation.
func loadJudgmentCatalog(filename string, home catalog.Dungeon) (*catalog.MichaelaJudgment, error) {
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	a, err := pvf.OpenScriptCache(filename)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	j, err := catalog.ImportMichaelaJudgment(a)
	if err != nil {
		return nil, err
	}
	d := j.Dungeons[j.Home]
	// ImportMichaelaHome projects the entrance only. The native dungeon
	// also contains three other rooms, which are not part of the lobby.
	var entrance uint32
	for _, room := range d.Rooms {
		if [2]byte{room.X, room.Y} == d.Start {
			entrance = room.ID
			break
		}
	}
	if j.Channel != 121 || j.Home != home.ID || d.MinimumLevel != home.MinimumLevel ||
		entrance == 0 || len(home.Rooms) != 1 || entrance != home.Rooms[0].ID || len(j.BossHP) == 0 {
		return nil, fmt.Errorf("incompatible judgment home or missing HP data")
	}
	return j, nil
}
