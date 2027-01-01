package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"fmt"
	"slices"
)

// Use before directory expansion only with the explicit observation flag.
// Real rows and both original channel metadata tables must agree; no wire
// response is created by exposing these two authentic lobbies.
func addLegacy83_95Observation567(base channel.Config, r *localRaidChannels, q *catalog.QuestCatalog, a *pvf.Archive, rules map[uint32]*catalog.LegacyRoute567, enabled bool) error {
	if !enabled {
		return nil
	}
	if r == nil || r.wc == nil || r.table == nil || q == nil || a == nil || a.Snapshot().Checksum != catalog.LateQuestResourceSource {
		return fmt.Errorf("legacy observation source missing")
	}
	source, e := world.LoadChannelTownTable(a, r.wc)
	if e != nil {
		return e
	}
	rows := base.LocalChannelRows()
	for _, id := range []uint32{83, 95} {
		v := rules[id]
		if v == nil || rows[id] == 0 || r.enabled(id) {
			return fmt.Errorf("legacy type%d source directory missing", id)
		}
		ar, ok := source.Rooms[id]
		sr, okay := r.table.Rooms[id]
		if !ok || !okay || ar != sr || ar.Town != v.Town || ar.Area != 0 {
			return fmt.Errorf("legacy type%d landing mismatch", id)
		}
		ad, ok := source.Admissions[id]
		old, okay := r.table.Admissions[id]
		verify := func(a world.ChannelTownAdmission) bool {
			return a.MinimumLevel != nil && uint32(*a.MinimumLevel) == v.MinLevel && a.UnlockQuest != nil && uint32(*a.UnlockQuest) == v.UnlockQuest && (v.Event == 0 && a.OpenEvent == nil || v.Event != 0 && a.OpenEvent != nil && uint32(*a.OpenEvent) == v.Event)
		}
		if !ok || !okay || !verify(ad) || !verify(old) {
			return fmt.Errorf("legacy type%d channel source admission", id)
		}
		if v.Event != 0 && !slices.Contains(channelOpenEvents565(base.Script()), uint16(v.Event)) {
			return fmt.Errorf("legacy channel open event absent")
		}
		for _, qid := range []uint32{v.UnlockQuest, v.JoinQuest} {
			d, ok := q.Quests[qid]
			if !ok || d.Script.Path == "" || len(d.Pending) != 0 || d.MinimumLevel > v.MinLevel {
				return fmt.Errorf("legacy source quest %d missing", qid)
			}
		}
		for _, p := range [][4]uint32{v.Recruiting, v.Waiting} {
			area, ok := r.wc.Areas[catalog.AreaKey(p[0], p[1])]
			if !ok || !slices.ContainsFunc(area.Walkable, func(rect [4]int32) bool { return world.Contains(rect, uint16(p[2]), uint16(p[3])) }) {
				return fmt.Errorf("legacy recruitment/waiting area %d/%d absent", p[0], p[1])
			}
		}
	}
	r.types = append(r.types, 83, 95)
	return nil
}
