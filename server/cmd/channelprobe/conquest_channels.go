package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"errors"
	"fmt"
	"slices"
)

// Key by the channel type of the server connection, never by client input.
type conquestCourse struct {
	rule catalog.Conquest
	loot *catalog.ConquestLoot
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
		out[typ] = &conquestCourse{rule, pools[content]}
	}
	return out, errors.Join(issues...)
}

func (d conquestDirectory) channels(base channel.Config, r *localRaidChannels) {
	rows := base.LocalChannelRows()
	for _, typ := range []uint32{101, 102, 103, 108, 109, 116, 117, 122} {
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
		r.types = append(r.types, typ)
	}
}

func (r localRaidChannels) conquestMask(rows []characters.Role) []byte {
	if !r.enabled(116) {
		return nil
	}
	b := make([]byte, 16)
	// The account channel bit shared with 106 is distinct from the role's
	// current quest state. Landing still checks quest acceptance/completion.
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
