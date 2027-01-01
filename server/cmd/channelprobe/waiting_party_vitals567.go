package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// A local special-party waiting room has an authenticated owner and a PVF
// town/area. This is only the town HUD's display initialization, never the
// actual dungeon health/MP values. Recruit rooms, regular town, foreign
// parties, loading gates and active dungeon scenes must not receive it.
func specialWaitingPartyActor567(c channel.Config, routes localRaidChannels, course *conquestCourse, conq *conquestSession, raid *raidSession, legion *legionSession, legions map[uint16]catalog.LegionSolo, role *characters.Role, town *world.Session, scene *tutorial.Session, normalGate bool) uint16 {
	if !routes.enabled(c.Type) || role == nil || town == nil || !town.Transient || normalGate || scene != nil && scene.Active || role.ID <= 0 || role.ID >= 65535 || town.Role.ID != role.ID || c.ServerID == 0 || c.ServerID > 255 || c.ChannelID == 0 || c.ChannelID > 255 {
		return 0
	}
	actor := uint16(role.ID)
	key := gamewire.RaidKey(actor, byte(c.ServerID), byte(c.ChannelID))
	pos := town.Position
	if course != nil {
		wait := course.rule.Waiting
		if conq != nil && wait.Town != 0 && pos.Town == wait.Town && pos.Area == wait.Area && conq.course == course && conq.key == key && conq.owner == role.ID && conq.phase != conquestIdle {
			return actor
		}
		return 0
	}
	route, ok := raidRoute(c.Type)
	if !ok || pos.Town != route.town {
		return 0
	}
	if route.raid != 0 {
		if raid != nil && raid.rule.Raid == route.raid && raid.roster.Request.Raid == route.raid && raid.roster.Key == key && raid.roster.Actor == actor && raid.waitingArea(pos.Area) {
			return actor
		}
		return 0
	}
	if legion != nil && legion.key == key {
		if rule, exists := legions[legion.content]; exists && rule.Content == legion.content && rule.Town == pos.Town && rule.Area == pos.Area && rule.Area != rule.CampArea {
			return actor
		}
	}
	return 0
}

// Native N9/N578 establishes the local roster, then N11 initializes its HUD.
// Also refresh on the authenticated waiting-room N24 placement. Move an
// existing exact self-peer to the end rather than sending it twice; preserve
// every other packet and never synthesize peers in combat or ordinary town.
func withSpecialWaitingPeer567(packets []gamewire.RaidPacket, actor uint16) []gamewire.RaidPacket {
	if actor == 0 {
		return packets
	}
	peer, err := gamewire.TownPartySelfPeer567(actor, 100)
	if err != nil {
		return packets
	}
	needs := false
	out := make([]gamewire.RaidPacket, 0, len(packets)+1)
	for _, p := range packets {
		if p.Kind == 0 && p.ID == 11 && bytes.Equal(p.Body, peer.Body) {
			needs = true
			continue
		}
		if p.Kind == 0 && (p.ID == 9 && len(p.Body) > 12 || p.ID == 578 && len(p.Body) > 8 || p.ID == 24 && len(p.Body) == 19) {
			needs = true
		}
		out = append(out, p)
	}
	if !needs {
		return packets
	}
	return append(out, peer)
}
