package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The native category1 owns both awakening subtypes; selected slots 0..9
// are second awakening, slots 10..19 are skill cutscenes. Category3 owns
// instant emoticons and has four selected keys.
type CutsceneEmoteCatalog567 struct {
	SecondDefault, FirstDefault uint32
	families                    map[uint32]byte
}

const (
	CutsceneSecond567 byte = 1
	CutsceneFirst567  byte = 2
	Emote567          byte = 3
)

func (c *CutsceneEmoteCatalog567) Family(id uint32) (byte, bool) {
	if c == nil {
		return 0, false
	}
	f, ok := c.families[id]
	return f, ok
}
func (c *CutsceneEmoteCatalog567) Page(id uint32) (byte, bool) {
	f, ok := c.Family(id)
	if !ok {
		return 0, false
	}
	if f == Emote567 {
		return 3, true
	}
	return 1, true
}
func (c *CutsceneEmoteCatalog567) Fits(category uint32, slot int, id uint32) bool {
	if c == nil || slot < 0 {
		return false
	}
	if category == 1 && slot < 20 {
		if id == 0 {
			return true
		}
		f, ok := c.Family(id)
		if !ok {
			return false
		}
		return slot < 10 && f == CutsceneSecond567 || slot >= 10 && f == CutsceneFirst567
	}
	if category == 3 && slot < 4 {
		if id == 0 {
			return true
		}
		f, ok := c.Family(id)
		return ok && f == Emote567
	}
	return false
}
func (c *CutsceneEmoteCatalog567) Default(id uint32) bool {
	return c != nil && (id == c.SecondDefault || id == c.FirstDefault)
}
func NewPVFCutsceneEmoteCatalog567(a *pvf.Archive) (*CutsceneEmoteCatalog567, error) {
	if a == nil {
		return nil, fmt.Errorf("missing cutscene and emoticon archive")
	}
	ts, e := a.Tokens("list/skin.lst")
	if e != nil {
		return nil, e
	}
	paths, e := IndexedPaths(ts)
	if e != nil {
		return nil, e
	}
	out := &CutsceneEmoteCatalog567{families: map[uint32]byte{}}
	for id, path := range paths {
		if id == 0 || id == ^uint32(0) {
			return nil, fmt.Errorf("invalid skin identity")
		}
		p := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
		if !strings.HasSuffix(p, ".skn") {
			continue
		}
		ts, e := a.Tokens(path)
		if e != nil {
			continue
		}
		t := section(ts, "[type]")
		sub := section(ts, "[sub type]")
		if len(t) != 1 || t[0].Type != 6 {
			continue
		}
		var f byte
		switch t[0].Text {
		case "skill cutscene":
			if len(sub) == 0 {
				f = CutsceneFirst567
			} else if len(sub) == 1 && sub[0].Type == 6 && sub[0].Text == "second awakening cutscene" {
				f = CutsceneSecond567
			}
		case "instant emoticon":
			if len(sub) == 0 {
				f = Emote567
			}
		}
		if f == 0 {
			continue
		}
		out.families[id] = f
		switch p {
		case "skin/skillcutscene/default.skn":
			if f != CutsceneFirst567 || out.FirstDefault != 0 {
				return nil, fmt.Errorf("invalid native first cutscene default")
			}
			out.FirstDefault = id
		case "skin/secondawakeningcutscene/default.skn":
			if f != CutsceneSecond567 || out.SecondDefault != 0 {
				return nil, fmt.Errorf("invalid native second cutscene default")
			}
			out.SecondDefault = id
		}
	}
	if out.FirstDefault == 0 || out.SecondDefault == 0 {
		return nil, fmt.Errorf("missing native awakening defaults")
	}
	return out, nil
}

// The category-specific registration resolves every skin directly from the
// current PVF and keeps ownership scope distinct from item attachment type.
type CutsceneEmoteUnlock567 struct {
	Template      uint32
	IDs           []uint32
	Page          byte
	AccountWide   bool
	CooldownMS    int32
	CooldownGroup int32
}

// Supported registration actions are chosen by the source skin IDs, not
// consumable name or a numeric range. Unknown actions remain on their own
// handlers and are never consumed by this path.
func (c *CutsceneEmoteCatalog567) IsRegistration(s Script) bool {
	a := section(s.Cells, "[action type]")
	if len(a) < 2 || a[0].Type != 6 || a[0].Text != "[add skin storage]" {
		return false
	}
	for _, v := range a[1:] {
		if v.Type == 0 && v.Value > 0 {
			if _, ok := c.Page(uint32(v.Value)); ok {
				return true
			}
		}
	}
	return false
}

func (c *CutsceneEmoteCatalog567) Unlock(item Item, level byte, job string, permanent, inTown, raid bool) (CutsceneEmoteUnlock567, error) {
	var result CutsceneEmoteUnlock567
	if c == nil || item.ID == 0 || !item.Stackable || item.Kind != "[waste]" || !inTown || !permanent || int32(level) < item.MinimumLevel || !c.IsRegistration(item.Source) {
		return result, fmt.Errorf("invalid or unavailable skin registration")
	}
	result.Template = item.ID
	seen := map[string]bool{}
	ids := map[uint32]bool{}
	tags := item.Source.Cells
	for i := 0; i < len(tags); {
		t := tags[i]
		if t.Type != 3 {
			return result, fmt.Errorf("invalid skin action field")
		}
		i++
		start := i
		for i < len(tags) && tags[i].Type != 3 {
			i++
		}
		v := tags[start:i]
		ok := true
		switch t.Text {
		case "[action type]":
			ok = len(v) >= 2 && v[0].Type == 6 && v[0].Text == "[add skin storage]"
			if ok {
				for _, cell := range v[1:] {
					id := uint32(cell.Value)
					page, found := c.Page(id)
					if cell.Type != 0 || id == 0 || id == ^uint32(0) || !found || c.Default(id) || result.Page != 0 && result.Page != page {
						ok = false
						break
					}
					result.Page = page
					if !ids[id] {
						ids[id] = true
						result.IDs = append(result.IDs, id)
					}
				}
			}
		case "[action target]":
			ok = len(v) == 1 && v[0].Type == 6
			if ok {
				switch v[0].Text {
				case "[account]":
					result.AccountWide = true
				case "[character]", "[charcter]", "[trade]":
				default:
					ok = false
				}
			}
		case "[action expiration info]":
			ok = len(v) >= 1 && v[0].Type == 6
			if ok {
				switch v[0].Text {
				case "[unlimit]", "[fatigue time monthly]":
					ok = len(v) == 1
				case "[period]":
					ok = len(v) == 2 && v[1].Type == 0 && v[1].Value > 0
				case "[date]":
					ok = len(v) == 2 && v[1].Type == 6
					if ok {
						_, e := time.Parse("2006-01-02 15:04:05", v[1].Text)
						ok = e == nil
					}
				default:
					ok = false
				}
			}
		case "[action usable place]":
			ok = len(v) > 0
			usable := false
			for _, p := range v {
				if p.Type != 6 {
					ok = false
					break
				}
				switch p.Text {
				case "[village]", "[seria room]":
					usable = true
				case "[dont use assult]":
					if raid {
						ok = false
					}
				default:
					ok = false
				}
			}
			ok = ok && usable
		case "[usable job]":
			ok = len(v) > 0
			allowed := false
			for _, j := range v {
				if j.Type != 6 {
					ok = false
					break
				}
				allowed = allowed || j.Text == "[all]" || strings.EqualFold(j.Text, job)
			}
			ok = ok && allowed
		case "[stackable type]":
			ok = len(v) == 2 && v[0].Type == 6 && v[0].Text == "[waste]" && v[1].Type == 0 && v[1].Value == 0
		case "[minimum level]":
			ok = len(v) == 1 && v[0].Type == 0 && v[0].Value >= 1 && v[0].Value <= int32(level)
		case "[cool time]":
			ok = len(v) == 1 && v[0].Type == 0 && v[0].Value > 0
			if ok {
				result.CooldownMS = v[0].Value
			}
		case "[cooltime group]":
			ok = len(v) == 1 && v[0].Type == 0 && v[0].Value > 0
			if ok {
				result.CooldownGroup = v[0].Value
			}
		// These are original C# PvfConsumableRules presentation/purchase metadata.
		// [need material] is a store purchase cost, not a second registration debit.
		case "[name]", "[name2]", "[explain]", "[flavor text]", "[grade]", "[rarity]", "[attach type]",
			"[icon]", "[icon marks]", "[/icon marks]", "[move wav]", "[item category]", "[/item category]",
			"[stack limit]", "[weight]", "[value]", "[field image]", "[price]",
			"[expiration date]", "[usable period]", "[expiration info]",
			"[need material]", "[/need material]", "[purchase limit]", "[/purchase limit]",
			"[booster selection is check same stackable item in inventory]", "[hide booster info]",
			"[overlap skin storage check]", "[check already own]", "[mileage item version]", "[medal]",
			"[effect maintenance]", "[cooltime maintenance]", "[stat change duration]",
			"[impossible contents]", "[/impossible contents]", "[string data]", "[damage font info]", "[index]",
			"[need pvp rank grade]", "[bidding start price]":
			continue
		case "[/action type]", "[/action usable place]", "[/usable job]":
			ok = len(v) == 0
		default:
			return result, fmt.Errorf("unsupported skin registration field %s", t.Text)
		}
		if !ok || seen[t.Text] && t.Text != "[action usable place]" && t.Text != "[/action usable place]" {
			return result, fmt.Errorf("invalid skin registration field %s", t.Text)
		}
		seen[t.Text] = true
	}
	if len(result.IDs) == 0 || !seen["[action type]"] || !seen["[/action type]"] || !seen["[usable job]"] ||
		!seen["[stackable type]"] || !seen["[action expiration info]"] ||
		seen["[action usable place]"] != seen["[/action usable place]"] || !slices.Contains([]byte{1, 3}, result.Page) {
		return result, fmt.Errorf("incomplete skin registration")
	}
	return result, nil
}
