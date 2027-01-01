package main

import (
	"dnflocal/internal/channel"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
)

// Call before the existing directory expansion. Refuse absent actual row:
// 127 from PVF supplies a channel TYPE, not a fabricated channel NUMBER.
func addEngravedObservationChannel567(base channel.Config, r *localRaidChannels, enabled bool) error {
	if !enabled {
		return nil
	}
	if r == nil || r.table == nil || r.enabled(world.EngravedChannel567) || base.LocalChannelRows()[world.EngravedChannel567] == 0 {
		return fmt.Errorf("engraved observation requires an actual msg10 type127 row")
	}
	room, ok := r.table.Rooms[world.EngravedChannel567]
	ad, yes := r.table.Admissions[world.EngravedChannel567]
	if !ok || !yes || room.Town != 253 || room.Area != 0 || ad.MinimumLevel == nil || *ad.MinimumLevel != 115 {
		return fmt.Errorf("engraved observation source unavailable")
	}
	r.types = append(r.types, world.EngravedChannel567)
	return nil
}

// Read-only diagnostic, never sends an ACK or interprets mode/route as
// content39. C12 and C2285 have generic shapes elsewhere; the 39 mode,
// N9 route, board notification and phase/HP/rotation are not confirmed.
// The caller must scope this to an authenticated type127 connection.
func observeEngravedEntry567(channelType uint32, id uint16, p []byte) map[string]any {
	if channelType != world.EngravedChannel567 {
		return nil
	}
	switch id {
	case 12:
		event := map[string]any{"kind": "engraved39_create_observed", "length": len(p)}
		if gamewire.ValidateMichaelaPartyCreate(p) == nil {
			n := int(binary.LittleEndian.Uint32(p[2:]))
			f := p[6+n:]
			if len(f) >= 29 {
				event["generic_shape"] = true
				event["party_mode"] = f[9]
				event["member_count"] = f[0]
				event["selection_raw"] = binary.LittleEndian.Uint32(f[24:])
				event["variant_raw"] = f[28]
			}
		}
		return event
	case 2285:
		if len(p) == 8 || len(p) == 16 {
			return map[string]any{"kind": "engraved39_start_observed", "length": len(p), "content_raw": binary.LittleEndian.Uint64(p)}
		}
	}
	return nil
}
