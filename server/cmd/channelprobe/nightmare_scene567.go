package main

import (
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
)

// A source-confirmed current 56.7.15 entry projection only. N27 byte 0
// selects mode 3 in the native reader (previous self-repair always used it
// for Conquest115), unlike the old all-zero common raid placeholder. N28
// still supplies the actual authored dungeon and difficulty 0, and N29
// retains the actual monster data. No arbitrary HP multiplier is applied.
func nightmareSceneEntry567(packets []gamewire.RaidPacket, dungeon uint32) error {
	if dungeon != 100004530 && dungeon != 100004531 {
		return fmt.Errorf("not a Nightmare challenge dungeon")
	}
	i, info := -1, -1
	for j, p := range packets {
		if p.Kind != 0 {
			continue
		}
		switch p.ID {
		case 27:
			if i != -1 || len(p.Body) != 45 {
				return fmt.Errorf("invalid Nightmare selection extent")
			}
			i = j
		case 28:
			if info != -1 || len(p.Body) != 49 || binary.LittleEndian.Uint32(p.Body) != dungeon || p.Body[4] != 0 {
				return fmt.Errorf("invalid Nightmare dungeon info")
			}
			info = j
		}
	}
	if i < 0 || info <= i || packets[i].Body[0] != 0 || packets[i].Body[1] != 0 || packets[i].Body[2] != 0 {
		return fmt.Errorf("invalid Nightmare scene ordering or mode")
	}
	b := append([]byte(nil), packets[i].Body...)
	b[0] = 1
	packets[i].Body = b
	return nil
}
