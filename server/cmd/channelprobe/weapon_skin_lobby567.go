package main

import (
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
)

// A temporary-channel lobby is an actual PVF town, but is intentionally
// transient so its position will not replace the ordinary saved town. The
// medicine/inventory gate must keep treating that as a separate context.
// Only cosmetic selection may use a confirmed, idle lobby placement.
type weaponSkinLobby567 struct {
	role                int64
	channel, town, area uint32
}

func (l *weaponSkinLobby567) confirmArrival(raids localRaidChannels, typ uint32, role int64, town *world.Session, r gamewire.AreaChange) bool {
	if town == nil || !raids.arrivalReport(typ, town.Position, r) {
		return false
	}
	return l.confirmPosition(raids, typ, role, town)
}

// Also used after a successful, validated native C35 in a special town.
// Neither path may accept client coordinates which failed world validation.
func (l *weaponSkinLobby567) confirmPosition(raids localRaidChannels, typ uint32, role int64, town *world.Session) bool {
	if role <= 0 || town == nil || town.Role.ID != role || !town.Transient || town.Catalog == nil || raids.table == nil || !raids.enabled(typ) {
		return false
	}
	room, ok := raids.table.Rooms[typ]
	if !ok || room.Town != town.Position.Town || town.Validate(town.Position) != nil {
		return false
	}
	*l = weaponSkinLobby567{role: role, channel: typ, town: town.Position.Town, area: town.Position.Area}
	return true
}

func (l weaponSkinLobby567) ready(typ uint32, role characters.Role, town *world.Session, busy bool) bool {
	return !busy && role.ID > 0 && l.role == role.ID && l.channel == typ && town != nil && town.Transient && town.Role.ID == role.ID && l.town == town.Position.Town && l.area == town.Position.Area
}
