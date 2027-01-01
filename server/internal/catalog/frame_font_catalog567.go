package catalog

import (
	"fmt"
	"slices"
	"time"
)

// Runtime definitions include all native damage font IDs, not just historic
// shop coupons. They never grant ownership by themselves.
func (t *UpgradeTicketCatalog) AllDamageFonts567() (map[uint32]bool, error) {
	if t == nil || t.archive == nil {
		return nil, fmt.Errorf("missing damage font PVF")
	}
	ts, e := t.archive.Tokens("list/skin.lst")
	if e != nil {
		return nil, e
	}
	paths, e := IndexedPaths(ts)
	if e != nil {
		return nil, e
	}
	out := map[uint32]bool{}
	for id, path := range paths {
		cells, e := t.archive.Tokens(path)
		if e != nil {
			continue
		}
		v := section(cells, "[type]")
		if len(v) == 1 && v[0].Type == 6 && v[0].Text == "damage font" {
			out[id] = true
		}
	}
	if !out[NormalFont567] || !out[CumulativeFont567] {
		return nil, fmt.Errorf("missing native defaults")
	}
	return out, nil
}
func (t *UpgradeTicketCatalog) FrameCatalogForSkin567() (*FrameSkinCatalog567, error) {
	return NewPVFFrameSkinCatalog567(t.archive)
}

type FrameFontUnlock567 struct {
	Template                  uint32
	Page                      byte
	IDs                       []uint32
	Account, ExcludeRaid      bool
	Level                     uint32
	CooldownMS, CooldownGroup uint32
	PeriodDays                uint32
}

// Resolve the actual owned item and its authored action. Existing item-lifetime
// policy accepts old dates/periods, matching the original self-repair server.
func (t *UpgradeTicketCatalog) FrameFontUnlock567(template uint32, frame *FrameSkinCatalog567, fonts map[uint32]bool) (FrameFontUnlock567, bool, error) {
	var out FrameFontUnlock567
	if t == nil {
		return out, false, nil
	}
	d, ok := t.StackableDef(template)
	if !ok {
		return out, false, nil
	}
	act := section(d.Source.Cells, "[action type]")
	if len(act) < 2 || act[0].Text != "[add skin storage]" {
		return out, false, nil
	}
	page := byte(255)
	ids := []uint32{}
	for _, x := range act[1:] {
		if x.Type != 0 || x.Value <= 0 {
			return out, false, nil
		}
		id := uint32(x.Value)
		p := byte(255)
		if fonts[id] {
			p = 2
		} else if _, ok := frame.Family(id); ok {
			p = 0
		}
		if p == 255 {
			return out, false, nil
		}
		if page != 255 && page != p {
			return out, true, fmt.Errorf("mixed skin registration pages")
		}
		page = p
		if slices.Contains(ids, id) {
			return out, true, fmt.Errorf("duplicate skin unlock")
		}
		ids = append(ids, id)
	}
	out = FrameFontUnlock567{Template: template, Page: page, IDs: ids, Level: uint32(d.MinimumLevel)}
	if d.Kind != "[waste]" || !d.Stackable || d.MinimumLevel < 1 {
		return out, true, fmt.Errorf("invalid skin consumable")
	}
	if slices.Contains(ids, NormalFont567) || slices.Contains(ids, CumulativeFont567) || slices.Contains(ids, frame.RaidDefault) || slices.ContainsFunc(ids, func(id uint32) bool { return slices.Contains(frame.Defaults[:], id) }) {
		return out, true, fmt.Errorf("cannot register innate default")
	}
	unwrap := func(tag string) []string {
		v := section(d.Source.Cells, tag)
		p := []string{}
		for _, x := range v {
			if x.Type != 6 {
				return nil
			}
			p = append(p, x.Text)
		}
		return p
	}
	jobs := unwrap("[usable job]")
	if len(jobs) != 0 && !slices.Equal(jobs, []string{"[all]"}) {
		return out, true, fmt.Errorf("unsupported skin job restriction")
	}
	scope := unwrap("[action target]")
	if len(scope) > 1 {
		return out, true, fmt.Errorf("invalid skin scope")
	}
	if len(scope) == 1 {
		switch scope[0] {
		case "[account]":
			out.Account = true
		case "[character]", "[charcter]", "[trade]":
		default:
			return out, true, fmt.Errorf("invalid skin scope")
		}
	}
	duration := section(d.Source.Cells, "[action expiration info]")
	valid := false
	if len(duration) > 0 && duration[0].Type == 6 {
		switch duration[0].Text {
		case "[unlimit]":
			valid = len(duration) == 1
		case "[fatigue time monthly]":
			valid = t.Source.PermanentItems && len(duration) == 1
		case "[period]":
			valid = len(duration) == 2 && duration[1].Type == 0 && duration[1].Value > 0
			if valid {
				out.PeriodDays = uint32(duration[1].Value)
			}
		case "[date]":
			if t.Source.PermanentItems && len(duration) == 2 && duration[1].Type == 6 {
				_, e := time.Parse("2006-01-02 15:04:05", duration[1].Text)
				valid = e == nil
			}
		}
	}
	if !valid {
		return out, true, fmt.Errorf("invalid skin duration")
	}
	places, e := textBlocks(d.Source.Cells, "action usable place")
	if e != nil {
		return out, true, e
	}
	for _, place := range places {
		for _, x := range place {
			if x.Type != 6 {
				return out, true, fmt.Errorf("invalid skin location")
			}
			switch x.Text {
			case "[village]", "[seria room]":
			case "[dont use assult]":
				out.ExcludeRaid = true
			default:
				return out, true, fmt.Errorf("unsupported skin location")
			}
		}
	}
	// These old coupons have no recovery/package action. Never consume an
	// item with a second unrelated action through a skin endpoint.
	for _, tag := range []string{"[hp recovery]", "[mp recovery]", "[package data]", "[cure]"} {
		if len(section(d.Source.Cells, tag)) != 0 {
			return out, true, fmt.Errorf("mixed skin item effect")
		}
	}
	cd := section(d.Source.Cells, "[cool time]")
	if len(cd) == 1 && cd[0].Type == 0 && cd[0].Value > 0 {
		out.CooldownMS = uint32(cd[0].Value)
	}
	cdg := section(d.Source.Cells, "[cooltime group]")
	if len(cdg) == 1 && cdg[0].Type == 0 && cdg[0].Value > 0 {
		out.CooldownGroup = uint32(cdg[0].Value)
	}
	return out, true, nil
}
