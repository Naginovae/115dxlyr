package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Key by the channel type of the server connection, never by client input.
type conquestCourse struct {
	dream                *catalog.DreamTowerRules567
	ember                *catalog.EmberRules567
	rule                 catalog.Conquest
	loot                 *catalog.ConquestLoot
	worldBoss            *catalog.WorldBossRule
	nightmareNative      bool
	nightmareDynamicFame *nightmareDynamicFame567
}
type conquestDirectory map[uint32]*conquestCourse

func loadConquests(a *pvf.Archive) (conquestDirectory, error) {
	routes, re := catalog.ImportConquest(a)
	pools, pe := catalog.ImportConquestLoot(a, routes)
	out := conquestDirectory{}
	issues := []error{re, pe}
	for content, rule := range routes {
		typ := uint32(rule.Channel)
		if rule.Content != content || typ == 0 || rule.MinimumLevel == 0 || rule.Fame == 0 || len(rule.Stages) == 0 || pools[content] == nil || out[typ] != nil {
			issues = append(issues, fmt.Errorf("conquest %d missing rules, maps or reward pool", content))
			continue
		}
		out[typ] = &conquestCourse{rule: rule, loot: pools[content]}
	}
	return out, errors.Join(issues...)
}

func (d conquestDirectory) channels(base channel.Config, r *localRaidChannels) {
	rows := base.LocalChannelRows()
	for _, typ := range []uint32{100, 101, 102, 103, 108, 109, 113, 116, 117, 122, 130} {
		x := d[typ]
		if x == nil || rows[typ] == 0 || r.enabled(typ) {
			continue
		}
		c := x.rule
		room, ok := r.table.Rooms[typ]
		if !ok || room.Town != c.Recruiting.Town || room.Area != 0 || room.Town != c.Waiting.Town {
			continue
		}
		admission, ok := r.table.Admissions[typ]
		if !ok || admission.MinimumLevel == nil || *admission.MinimumLevel != int(c.MinimumLevel) {
			continue
		}
		walkable := func(area *catalog.ConquestArea) bool {
			a, exists := r.wc.Areas[catalog.AreaKey(area.Town, area.Area)]
			if !exists || len(a.Walkable) == 0 {
				return false
			}
			// A few recruiting scripts specify a height above the walkway.
			// Keep the authored area, projecting only the position onto its floor.
			best := int64(-1)
			var px, py uint16
			for _, rect := range a.Walkable {
				if world.Contains(rect, area.X, area.Y) {
					return true
				}
				x := max(rect[0], min(rect[0]+rect[2]-1, int32(area.X)))
				y := max(rect[1], min(rect[1]+rect[3]-1, int32(area.Y)))
				if x < 0 || y < 0 || x > 65535 || y > 65535 || !world.Contains(rect, uint16(x), uint16(y)) {
					continue
				}
				dx, dy := int64(x)-int64(area.X), int64(y)-int64(area.Y)
				if dist := dx*dx + dy*dy; best < 0 || dist < best {
					best, px, py = dist, uint16(x), uint16(y)
				}
			}
			if best < 0 {
				return false
			}
			area.X, area.Y = px, py
			return true
		}
		if !walkable(&c.Waiting) || !walkable(&c.Recruiting) {
			continue
		}
		x.rule = c
		// The channel table still names Bleeding Mine quest 22949. The
		// library's own course uses level and fame, without that quest.
		// Correct just this lobby in the local copy. Keep other gates intact.
		if typ == 116 && c.Content == 35 && c.CounterDungeon == 100005013 &&
			c.RequiredQuest == 0 && admission.UnlockQuest != nil && *admission.UnlockQuest == 22949 {
			adjusted := *r.table
			adjusted.Admissions = maps.Clone(adjusted.Admissions)
			admission.UnlockQuest = nil
			adjusted.Admissions[typ] = admission
			r.table = &adjusted
		}
		r.types = append(r.types, typ)
	}
}

func (r localRaidChannels) conquestMask(rows []characters.Role) []byte {
	if !r.enabled(116) {
		return nil
	}
	b := make([]byte, 16)
	// The shared account bit affects visibility. Each role still has its
	// own level check at landing and fame check before creating a party.
	if slices.ContainsFunc(rows, func(v characters.Role) bool { return v.Level >= 115 }) {
		b[0] = 1
	}
	return b
}

func (course *conquestCourse) areaAllowed(s *conquestSession, area uint32) bool {
	if course == nil {
		return true
	}
	r := course.rule
	if area == 0 || area == r.Recruiting.Area {
		return s.key == 0 || s.phase == conquestParty || area == r.Waiting.Area
	}
	return area == r.Waiting.Area && s.key != 0 && s.course == course
}
