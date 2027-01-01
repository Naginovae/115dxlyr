package main

import (
	"dnflocal/internal/channel"
	"dnflocal/internal/world"
	"fmt"
)

func addAuctionRoomObservation567(base channel.Config, r *localRaidChannels, room world.ChannelTownRoom) error {
	if r == nil || r.table == nil || r.enabled(world.AuctionRoomChannel567) || base.LocalChannelRows()[world.AuctionRoomChannel567] == 0 || room.Town != world.AuctionRoomTown567 || room.Area != 0 || room.X != 565 || room.Y != 234 || r.table.Rooms[world.AuctionRoomChannel567] != room {
		return fmt.Errorf("auction observation requires actual directory and exact room")
	}
	r.types = append(r.types, world.AuctionRoomChannel567)
	return nil
}

// The only proven legacy bid command (C1902) belongs to an active raid run,
// not this standalone lobby. Log and refuse it, and all generic battle entry
// commands, rather than charge materials or fabricate lots/status.
func auctionRoomBlocks567(op uint16) bool {
	switch op {
	case 12, 15, 16, 1902, 2285:
		return true
	}
	return false
}
