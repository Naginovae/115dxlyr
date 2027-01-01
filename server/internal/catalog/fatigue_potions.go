package catalog

import (
	"dnflocal/internal/pvf"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// DailyCashFatigue50 is the current CN cash commodity's exact daily-deleted item.
const DailyCashFatigue50 uint32 = 490709073

type FatiguePotion struct {
	Template              uint32
	Source                Script
	Amount                uint16
	DailyUses             uint32 // zero means the script does not impose a daily limit
	CooldownMS            uint32
	MinimumLevel          uint32
	MaximumLevel          uint32
	AssaultRestricted     bool
	Village, Dungeon      bool
	Expires               string
	DailyDelete           bool
	MaxRemainingExclusive uint16
}
type FatiguePotions struct {
	Source  pvf.ArchiveSnapshot
	Items   map[uint32]FatiguePotion
	Pending map[uint32]string
	Resolve func(uint32) (FatiguePotion, bool) `json:"-"`
}

func ParseFatiguePotion(id uint32, s Script) (FatiguePotion, error) {
	p := FatiguePotion{Template: id, Source: s, MinimumLevel: 1}
	action := section(s.Cells, "[action type]")
	if len(action) != 2 || action[0].Text != "[add fatigue]" || action[1].Type != 0 || action[1].Value <= 0 || action[1].Value > 156 {
		return p, fmt.Errorf("not a supported fatigue action")
	}
	p.Amount = uint16(action[1].Value)
	kind := section(s.Cells, "[stackable type]")
	if len(kind) != 2 || kind[0].Text != "[expert town potion]" {
		return p, fmt.Errorf("unsupported fatigue item kind")
	}
	for tag, dest := range map[string]*uint32{"[total usable count]": &p.DailyUses, "[cool time]": &p.CooldownMS, "[minimum level]": &p.MinimumLevel, "[maximum level]": &p.MaximumLevel} {
		v := section(s.Cells, tag)
		// The 10/30/50-point CN shop items have a one-second cooldown but
		// no total-use tag. The separate daily item explicitly supplies one.
		if v == nil {
			continue
		}
		if len(v) != 1 || v[0].Type != 0 || v[0].Value < 0 || (tag == "[total usable count]" && v[0].Value == 0) {
			return p, fmt.Errorf("missing positive %s", tag)
		}
		*dest = uint32(v[0].Value)
	}
	mode := section(s.Cells, "[use action packet]")
	if len(mode) != 1 || mode[0].Type != 0 || mode[0].Value != 1 {
		return p, fmt.Errorf("unsupported action packet mode")
	}
	// 490709073 is the exact current cash item. Its original PVF has
	// [daily delete item] 1; permanent projection can omit that lifetime
	// tag, but must not bypass the authored daily purchase/expiration rule.
	daily := section(s.Cells, "[daily delete item]")
	if id == DailyCashFatigue50 {
		if p.Amount != 50 || p.CooldownMS != 1000 || len(daily) > 0 && (len(daily) != 1 || daily[0].Type != 0 || daily[0].Value != 1) {
			return p, fmt.Errorf("unexpected daily cash fatigue rule")
		}
		p.DailyDelete = true
		// Exact chn_explain_490709073: only when remaining fatigue <106.
		p.MaxRemainingExclusive = 106
	}
	if len(section(s.Cells, "[usable period]")) > 0 || len(section(s.Cells, "[need material]")) > 0 || len(daily) > 0 && !p.DailyDelete || len(section(s.Cells, "[weekly delete item]")) > 0 {
		return p, fmt.Errorf("timed instance/material potion not yet modelled")
	}
	if p.MaximumLevel != 0 && p.MaximumLevel < p.MinimumLevel {
		return p, fmt.Errorf("invalid fatigue level range")
	}
	// Unsupported contextual requirements must not silently become free use.
	for _, tag := range []string{"[possible job and grow type]", "[cooltime group]", "[possible events]", "[event id]", "[hp recovery]", "[mp recovery]", "[package data]"} {
		if len(section(s.Cells, tag)) > 0 {
			return p, fmt.Errorf("unsupported fatigue requirement %s", tag)
		}
	}
	// `gift` forbids gifting, not drinking this acquired item. Keep the
	// original source tag intact for the gifting path. Other impossible-content
	// values remain unsupported until their effect on consumption is known.
	for _, v := range section(s.Cells, "[impossible contents]") {
		if v.Type != 6 || v.Text != "gift" && !(id == DailyCashFatigue50 && v.Text == "ban redeemitem") {
			return p, fmt.Errorf("unsupported fatigue requirement [impossible contents]")
		}
	}
	jobs := section(s.Cells, "[usable job]")
	if len(jobs) > 0 && (len(jobs) != 1 || jobs[0].Type != 6 || jobs[0].Text != "[all]") {
		return p, fmt.Errorf("unsupported fatigue job restriction")
	}
	maintenance := section(s.Cells, "[cooltime maintenance]")
	if len(maintenance) > 0 && (len(maintenance) != 3 || maintenance[0].Type != 0 || maintenance[1].Type != 0 || maintenance[2].Type != 0 || maintenance[0].Value != 1 || maintenance[1].Value != 1 || maintenance[2].Value != 1) {
		return p, fmt.Errorf("unsupported cooldown maintenance")
	}
	places := section(s.Cells, "[action usable place]")
	// Previous native 115 PvfFatigueRecovery explicitly defaults an absent
	// placement tag to town only. Do not infer dungeon access.
	if len(places) == 0 {
		p.Village = true
	}
	for _, v := range places {
		switch v.Text {
		case "[village]", "[seria room]":
			p.Village = true
		case "[dungeon]":
			p.Dungeon = true
		case "[dont use assult]":
			// Excludes Assault mode. It does not grant access to a scene.
			p.AssaultRestricted = true
		default:
			return p, fmt.Errorf("unsupported fatigue place")
		}
	}
	if !p.Village && !p.Dungeon {
		return p, fmt.Errorf("missing fatigue use place")
	}
	expiry := section(s.Cells, "[expiration date]")
	if len(expiry) > 0 {
		if len(expiry) != 1 || expiry[0].Text == "" {
			return p, fmt.Errorf("invalid fatigue expiration")
		}
		p.Expires = expiry[0].Text
		if _, e := time.ParseInLocation("2006-01-02 15:04:05", p.Expires, time.FixedZone("China", 8*3600)); e != nil {
			return p, e
		}
	}
	return p, nil
}
func LoadFatiguePotions(path, hash string) (FatiguePotions, error) {
	var c FatiguePotions
	b, e := os.ReadFile(path)
	if e != nil {
		return c, e
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return c, e
	}
	if c.Source.Checksum != hash {
		return c, fmt.Errorf("fatigue source mismatch")
	}
	for id, p := range c.Items {
		v, e := ParseFatiguePotion(id, p.Source)
		if e != nil || v.Amount != p.Amount || v.DailyUses != p.DailyUses || v.CooldownMS != p.CooldownMS {
			return c, fmt.Errorf("invalid fatigue projection %d", id)
		}
		c.Items[id] = v
	}
	return c, nil
}

// Lazy direct lookup through the exact current list/stackable.lst, independent
// of shop membership. Cache valid and refused results; never infer actions
// from names or the client request.
func NewFatiguePotionResolver(a *pvf.Archive) func(uint32) (FatiguePotion, bool) {
	if a == nil {
		return nil
	}
	var once sync.Once
	var index map[uint32]string
	var cache sync.Map
	type result struct {
		rule FatiguePotion
		ok   bool
	}
	return func(id uint32) (FatiguePotion, bool) {
		if old, ok := cache.Load(id); ok {
			v := old.(result)
			return v.rule, v.ok
		}
		once.Do(func() {
			if cells, e := a.Tokens("list/stackable.lst"); e == nil {
				index, _ = IndexedPaths(cells)
			}
		})
		var v result
		if path := index[id]; path != "" {
			if script, e := ReadScript(a, path); e == nil {
				v.rule, e = ParseFatiguePotion(id, script)
				v.ok = e == nil
			}
		}
		cache.Store(id, v)
		return v.rule, v.ok
	}
}
