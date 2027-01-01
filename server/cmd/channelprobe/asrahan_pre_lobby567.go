package main

import (
	"dnflocal/internal/channel"
	"dnflocal/internal/world"
	"fmt"
)

func addAsrahanPreObservation567(base channel.Config, r *localRaidChannels, lobby world.AsrahanPreLobby567) error {
	if r == nil || r.table == nil || r.enabled(world.AsrahanPreChannel567) || base.LocalChannelRows()[world.AsrahanPreChannel567] == 0 || lobby.Fame != 26633 || lobby.Dungeon != 100003689 || r.table.Rooms[92] != lobby.Recruiting {
		return fmt.Errorf("asrahan observation requires authentic msg10 and PVF lobby")
	}
	r.asrahanPreFame567 = lobby.Fame
	r.types = append(r.types, world.AsrahanPreChannel567)
	return nil
}

// Do not fall through into ordinary quest/raid start paths. C2145–2147
// are the old Asrahan-pre commands; C12/15/16/2285 are generic start paths.
func asrahanPreObservationBlocks567(op uint16) bool {
	switch op {
	case 12, 15, 16, 2145, 2146, 2147, 2285:
		return true
	}
	return false
}
