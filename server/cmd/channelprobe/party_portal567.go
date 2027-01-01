package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
	"slices"
)

// S36 error 19 is the current client's native "create required team" event:
// 14549cc20 reads u16 error, u32 destination town, u32 area; the 0x13
// branch invokes 143b08be0 to dispatch the appropriate recruitment UI.
// Do not send a success placement or make a team on the player's behalf.
func partyPortalGate567(c channel.Config, routes localRaidChannels, course *conquestCourse, s *conquestSession, raid *raidSession, legion *legionSession, legions map[uint16]catalog.LegionSolo, role *characters.Role, town *world.Session, req gamewire.AreaChange, body []byte) uint16 {
	if !routes.enabled(c.Type) || town == nil || town.Catalog == nil || !town.Transient || role == nil || role.ID <= 0 || role.ID >= 65535 || role.ID != town.Role.ID || c.ServerID > 255 || c.ChannelID > 255 {
		return 0
	}
	key := gamewire.RaidKey(uint16(role.ID), byte(c.ServerID), byte(c.ChannelID))
	var recruit, waiting catalog.ConquestArea
	var owned, eligible, found, otherTeam bool
	if course != nil {
		recruit, waiting = course.rule.Recruiting, course.rule.Waiting
		found = recruit.Town != 0 && waiting.Town != 0
		owned = s != nil && s.course == course && s.key == key && s.owner == role.ID && s.phase != conquestIdle
		// The existing creation handler retains entry quota, fame and quest
		// checks. Showing the dialog never spends or grants admission.
		client := conquestClient{course: course, role: role, town: town, key: key}
		eligible = client.validate() == nil && client.eligible() == nil
		otherTeam = s != nil && s.key != 0 && !owned
	} else if route, ok := raidRoute(c.Type); ok {
		if route.raid != 0 {
			// ImportRaidRecruitment verifies authored waiting room town/2.
			// The actual channel catalogue verifies its recruiting portal.
			recruit = catalog.ConquestArea{Town: route.town, Area: 1}
			waiting = catalog.ConquestArea{Town: route.town, Area: 2}
			found = true
			owned = raid != nil && raid.rule.Raid == route.raid && raid.roster.Key == key && raid.roster.Actor == uint16(role.ID) && raid.roster.Request.Raid == route.raid
			eligible = raid != nil && raid.rule.Raid == route.raid && raid.rule.Parties > 0 && int(role.Level) >= route.level
			otherTeam = raid != nil && raid.roster.Key != 0 && !owned
		} else if route.raid == 0 {
			for _, rule := range legions {
				if rule.Town != route.town || rule.Town != req.Town || rule.Area != req.Area || rule.CampArea == rule.Area {
					continue
				}
				recruit = catalog.ConquestArea{Town: rule.Town, Area: rule.CampArea}
				waiting = catalog.ConquestArea{Town: rule.Town, Area: rule.Area}
				found = true
				if legion != nil && legion.key == key && legion.content == rule.Content {
					owned = true
				}
				if uint32(role.Level) >= rule.Level && role.Fame >= rule.Fame {
					eligible = true
				}
			}
			otherTeam = legion != nil && legion.key != 0 && !owned
		}
	}
	if !found || req.Town != waiting.Town || req.Area != waiting.Area || (recruit.Town == waiting.Town && recruit.Area == waiting.Area) || (town.Position.Town == waiting.Town && town.Position.Area == waiting.Area) {
		return 0
	}
	// Only the real adjacent recruiting entrance can trigger recruitment.
	// Wrong source, wrong group or malformed coordinates do not move.
	if req.PreviousTown != town.Position.Town || uint32(req.PreviousArea) != town.Position.Area {
		return 4
	}
	if owned {
		return 0
	} // the ordinary movement validator still runs
	if otherTeam || town.Position.Town != recruit.Town || town.Position.Area != recruit.Area || !eligible || req.Flag > 5 || req.Extra != 0 || req.Tail != [2]byte{} {
		return 4
	}
	a, ok := town.Catalog.Areas[catalog.AreaKey(recruit.Town, recruit.Area)]
	if !ok || !slices.ContainsFunc(a.Portals, func(p catalog.Portal) bool { return p.Town == waiting.Town && p.Area == waiting.Area }) {
		return 4
	}
	// Same normal PVF level/quest/reciprocal-bound validation, in a copy
	// of the transient session: no position, database or group mutation.
	probe := *town
	probe.Role = *role
	if _, err := probe.Handle(36, body); err != nil {
		return 4
	}
	if probe.Position.Town != waiting.Town || probe.Position.Area != waiting.Area {
		return 4
	}
	return 19
}
