package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// The death dialog offers exactly one loose coin. Ordinary shop bundles
// must never trigger a resurrection or change the pending return timer.
func deathShopRequest(s *tutorial.Session, role int64, product catalog.CeraShopProduct, seq uint16) (bool, error) {
	if product.CommodityID != 100004 {
		return false, nil
	}
	if s.RevivalPurchaseReplay(seq) {
		return false, fmt.Errorf("revive coin already delivered")
	}
	if !s.PlayerDead() {
		return false, nil
	}
	if s.Role != role || product.Section != "[coin]" || !product.Stackable || product.ItemID != 1 ||
		product.Count != 1 || product.GoldPrice != 0 || product.CeraPrice == 0 || !s.CanBuyRevival(seq) {
		return false, fmt.Errorf("single revive coin not available for this death")
	}
	return true, nil
}

func soloDeathDeadline(s *tutorial.Session, town *world.Session, role *characters.Role) time.Time {
	if s == nil || town == nil || town.Transient || role == nil || town.Role.ID != role.ID || s.Role != role.ID {
		return time.Time{}
	}
	return s.DeathDeadline()
}

// CMD42 is an explicit abandonment. It does not settle the dungeon or
// activate the first-tutorial graduation path. Use the pre-run placement,
// never the coordinates reported by the character's death in the room.
func normalReturnPackets(s *tutorial.Session, town *world.Session) ([]entryPacket, error) {
	if s == nil || !s.Active || !s.Normal || s.Raid || town == nil || town.Transient ||
		s.Actor == 0 || int64(s.Actor) != s.Role || s.Role != town.Role.ID {
		return nil, fmt.Errorf("ordinary return requires the current character's dungeon")
	}
	// The server accepted this town before starting the dungeon. No
	// coordinate is supplied by the return request. The last position may
	// be on the portal itself, just outside the walkable rectangle.
	used, limit := s.FatigueUsed, s.FatigueLimit
	if s.Store != nil {
		if u, l, err := s.Store.FatigueState(context.Background(), s.Role); err == nil {
			used, limit = u, l
		}
	}
	if limit == 0 {
		used, limit = town.Role.FatigueUsed, town.Role.Fatigue
	}
	s.FatigueUsed, s.FatigueLimit = used, limit
	packets := []entryPacket{{"dungeon_return_fatigue", 0, 36, gamewire.FatigueState(used, limit)}}
	packets = append(packets, abandonPlacement(town)...)
	s.Exit()
	return packets, nil
}

func abandonPlacement(town *world.Session) []entryPacket {
	out := []entryPacket{{"dungeon_return_ack", 1, 42, []byte{1}}}
	for _, packet := range town.Placement() {
		out = append(out, entryPacket{packet.Name, packet.Kind, packet.ID, packet.Body})
	}
	state := binary.LittleEndian.AppendUint16([]byte{1}, uint16(town.Role.ID))
	return append(out, entryPacket{"dungeon_return_state", 0, 3, append(state, 0)})
}

// A second CMD42 can arrive before the client has installed the town. Allow
// one placement refresh, scoped to this character and the original town.
type recentDungeonExit struct {
	role       int64
	town, area uint32
	until      time.Time
}

func (r *recentDungeonExit) record(now time.Time, town *world.Session) {
	*r = recentDungeonExit{town.Role.ID, town.Position.Town, town.Position.Area, now.Add(30 * time.Second)}
}
func (r *recentDungeonExit) retry(now time.Time, town *world.Session) []entryPacket {
	previous := *r
	*r = recentDungeonExit{}
	if !now.Before(previous.until) || town == nil || town.Transient || previous.role != town.Role.ID || previous.town != town.Position.Town || previous.area != town.Position.Area {
		return nil
	}
	return abandonPlacement(town)
}
