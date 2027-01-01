package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

// Native unlimited stat potion: the actual PVF appendage is executed by the
// CN client from the original C44 success template, not reconstructed stat rows.
type UnlimitedStatPotion567 struct {
	Template, MinimumLevel, Group, CooldownMS, DurationMS uint32
	AppendageGroup                                        uint32
	Changes                                               []StatPotionChange567
}
type StatPotionChange567 struct {
	Operator, Stat string
	Amount         int32
}

// Resolve only unlimited stat potions, not fatigue, quest helpers or event boxes.
func (c *UpgradeTicketCatalog) UnlimitedStatPotion567(id uint32) (UnlimitedStatPotion567, bool, error) {
	if c == nil {
		return UnlimitedStatPotion567{}, false, nil
	}
	s, e := c.StackableScript(id)
	if e != nil {
		return UnlimitedStatPotion567{}, false, nil
	}
	if !shopTag(s, "[stackable type]", "[unlimited waste]", 0) || len(section(s.Cells, "[stat change]")) == 0 {
		return UnlimitedStatPotion567{}, false, nil
	}
	rule, e := ParseUnlimitedStatPotion567(id, s, c.Source.PermanentItems)
	return rule, true, e
}

// Strict subset of original C# PvfClientStatPotion/PvfClientUnlimitedBuff.
// Accept only the currently verified native stat/quick-use and lifecycle tags.
// Unknown restrictions or mixed actions must not fall through to generic use.
func ParseUnlimitedStatPotion567(id uint32, s Script, permanent bool) (UnlimitedStatPotion567, error) {
	var r UnlimitedStatPotion567
	bad := func() (UnlimitedStatPotion567, error) {
		return UnlimitedStatPotion567{}, fmt.Errorf("unsupported unlimited stat potion %d", id)
	}
	if permanent {
		s.Cells = pvf.PermanentItemTokens(s.Cells)
	}
	if id == 0 || !shopTag(s, "[stackable type]", "[unlimited waste]", 0) || !shopTag(s, "[usable job]", "[all]") || !shopTag(s, "[stack limit]", 1) || !shopTag(s, "[quick slot auto use item]", 1, 1) {
		return bad()
	}
	allowed := map[string]bool{}
	for _, k := range strings.Split("name|explain|flavor text|grade|rarity|usable job|attach type|minimum level|cool time|icon|icon marks|field image|stackable type|item group name|move wav|stack limit|expert type|cooltime group|stat change duration|effect maintenance|cooltime maintenance|appendage group|stat change|hide stat change|quick slot auto use item|use effect explain|item category|hide booster info|APID string", "|") {
		allowed["["+strings.ToLower(k)+"]"] = true
	}
	seen := map[string]bool{}
	for _, t := range s.Cells {
		if t.Type != 3 || strings.HasPrefix(t.Text, "[/") {
			continue
		}
		k := strings.ToLower(t.Text)
		if !allowed[k] || seen[k] {
			return bad()
		}
		seen[k] = true
	}
	r.Template = id
	for tag, dst := range map[string]*uint32{"[minimum level]": &r.MinimumLevel, "[cool time]": &r.CooldownMS, "[cooltime group]": &r.Group} {
		v := section(s.Cells, tag)
		if len(v) != 1 || v[0].Type != 0 || v[0].Value <= 0 {
			return bad()
		}
		*dst = uint32(v[0].Value)
	}
	dur := section(s.Cells, "[stat change duration]")
	if len(dur) != 2 || dur[0].Type != 0 || dur[0].Value <= 0 || dur[1].Text != "myself" {
		return bad()
	}
	r.DurationMS = uint32(dur[0].Value)
	if r.DurationMS != r.CooldownMS {
		return bad()
	}
	for tag, arity := range map[string]int{"[effect maintenance]": 4, "[cooltime maintenance]": 3} {
		if seen[tag] {
			v := section(s.Cells, tag)
			if len(v) != arity {
				return bad()
			}
			for _, x := range v {
				if x.Type != 0 || x.Value != 0 {
					return bad()
				}
			}
		}
	}
	if seen["[appendage group]"] {
		v := section(s.Cells, "[appendage group]")
		if len(v) != 1 || v[0].Type != 0 || v[0].Value <= 0 {
			return bad()
		}
		r.AppendageGroup = uint32(v[0].Value)
	}
	if seen["[expert type]"] && !shopTag(s, "[expert type]", "[alchemist]") {
		return bad()
	}
	if seen["[item category]"] && !shopTag(s, "[item category]", "event") {
		return bad()
	}
	for _, tag := range []string{"[hide booster info]", "[use effect explain]"} {
		if seen[tag] && !shopTag(s, tag, 0) && !shopTag(s, tag, 1) {
			return bad()
		}
	}
	if seen["[hide stat change]"] && len(section(s.Cells, "[hide stat change]")) != 0 {
		return bad()
	}
	stat := section(s.Cells, "[stat change]")
	if len(stat) == 0 || len(stat)%3 != 0 {
		return bad()
	}
	stats := map[string]bool{}
	for i := 0; i < len(stat); i += 3 {
		op, n, key := stat[i], stat[i+1], stat[i+2]
		if op.Type != 6 || n.Type != 0 || key.Type != 6 || stats[key.Text] {
			return bad()
		}
		stats[key.Text] = true
		switch key.Text {
		case "physical attack bonus", "magical attack bonus":
			if op.Text != "%" || n.Value <= 0 || n.Value > 100 {
				return bad()
			}
		case "skill cool time compound":
			if op.Text != "%" || n.Value >= 0 || n.Value < -100 || !shopTag(s, "[APID string]", "skill cool time compound") {
				return bad()
			}
		case "hp max", "mp max", "move speed", "cast speed", "attack speed":
			if op.Text != "+" || n.Value <= 0 {
				return bad()
			}
		default:
			return bad()
		}
		r.Changes = append(r.Changes, StatPotionChange567{op.Text, key.Text, int32(n.Value)})
	}
	if seen["[apid string]"] && !stats["skill cool time compound"] {
		return bad()
	}
	return r, nil
}
