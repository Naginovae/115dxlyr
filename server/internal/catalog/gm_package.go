package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"sort"
	"strings"
)

// GMPackageGift is a source-resolved native title or real odd. Operators choose
// roles and a package; no arbitrary raw equipment bytes are accepted.
type GMPackageGift struct {
	Template   uint32
	Kind       string
	Skill      uint16
	Pool       uint16
	Index      byte
	OddType    byte
	OddMax     byte
	Durability uint16
}
type gmBranch struct {
	job    string
	growth byte
}
type GMPackageCatalog struct {
	branches map[gmBranch]uint16
	titles   map[string]map[uint16]GMPackageGift
	jades    map[byte]GMPackageGift
	jobs     []string
}

var gmJobs = []string{"[swordman]", "[fighter]", "[gunner]", "[mage]", "[priest]", "[at gunner]", "[thief]", "[at fighter]", "[at mage]", "[demonic swordman]", "[creator mage]", "[at swordman]", "[knight]", "[demonic lancer]", "[at priest]", "[gun blader]", "[archer]", "[imperial knight]"}

// The five support advancements and awakening IDs are the original 12/30
// self-repair vocational mapping (not character IDs). Every assigned skill
// must also resolve to a matching +2 row in the current native title table.
var gmSupportAwake = map[gmBranch]uint16{{"[mage]", 5}: 343, {"[priest]", 1}: 84, {"[at gunner]", 5}: 430, {"[at priest]", 1}: 33, {"[archer]", 1}: 57}
var gmTitleTemplate = map[string]uint32{"[swordman]": 400330836, "[at swordman]": 400330837, "[at fighter]": 400330838, "[fighter]": 400330839, "[gunner]": 400330840, "[at gunner]": 400330841, "[at mage]": 400330842, "[mage]": 400330843, "[priest]": 400330844, "[at priest]": 400330845, "[thief]": 400330846, "[knight]": 400330847, "[demonic lancer]": 400330848, "[gun blader]": 400330849, "[archer]": 400330850, "[demonic swordman]": 400330851, "[creator mage]": 400330852, "[imperial knight]": 400330885}

func ImportGMPackages(a *pvf.Archive) (*GMPackageCatalog, error) {
	if a == nil {
		return nil, fmt.Errorf("missing GM package source")
	}
	out := &GMPackageCatalog{branches: map[gmBranch]uint16{}, titles: map[string]map[uint16]GMPackageGift{}, jades: map[byte]GMPackageGift{}, jobs: append([]string(nil), gmJobs...)}
	b, e := a.Tokens("skill/switchingsupportskill.etc")
	if e != nil {
		return nil, e
	}
	for i, v := range b {
		if v.Type == 3 && v.Text == "[character type]" {
			if i+5 >= len(b) || b[i+1].Type != 6 || b[i+2].Type != 0 || b[i+2].Value < 0 || b[i+2].Value > 255 || b[i+3].Text != "[skill]" || b[i+4].Type != 0 || b[i+4].Value <= 0 || b[i+4].Value > 65535 {
				return nil, fmt.Errorf("invalid primary buff branch")
			}
			k := gmBranch{"[" + b[i+1].Text + "]", byte(b[i+2].Value)}
			if _, ok := out.branches[k]; ok {
				return nil, fmt.Errorf("duplicate buff branch")
			}
			out.branches[k] = uint16(b[i+4].Value)
		}
	}
	t, e := a.Tokens("etc/randomtitleenchant.etc")
	if e != nil {
		return nil, e
	}
	type row struct {
		job   string
		skill uint16
		index byte
	}
	pool := map[uint16]row{}
	for i := 0; i+7 < len(t); i++ {
		if t[i].Type != 3 || t[i].Text != "[index]" {
			continue
		}
		// Exact deterministic +2 pool only; no selecting one effect from a
		// weighted multi-effect roll or inventing skill level.
		if t[i+1].Type != 0 || t[i+1].Value <= 0 || t[i+1].Value > 65535 || t[i+2].Type != 0 || t[i+2].Value <= 0 || t[i+2].Value > 255 || t[i+3].Value != 1 || t[i+4].Value <= 0 || t[i+5].Type != 6 || t[i+6].Type != 0 || t[i+6].Value <= 0 || t[i+6].Value > 65535 || t[i+7].Type != 0 || t[i+7].Value != 2 || i+8 >= len(t) || t[i+8].Text != "[/index]" {
			continue
		}
		pool[uint16(t[i+1].Value)] = row{t[i+5].Text, uint16(t[i+6].Value), byte(t[i+2].Value)}
	}
	eq, e := ordinaryIndexedPaths(a, "list/equipment.lst")
	if e != nil {
		return nil, e
	}
	stk, e := ordinaryIndexedPaths(a, "list/stackable.lst")
	if e != nil {
		return nil, e
	}
	eqsrc := map[uint32][]pvf.Token{}
	for job, id := range gmTitleTemplate {
		v, e := a.Tokens(eq[id])
		if e != nil {
			return nil, e
		}
		kind := section(v, "[equipment type]")
		if len(kind) == 0 || kind[0].Text != "[title name]" || !titleEnchantJob(v, job) {
			return nil, fmt.Errorf("invalid native title %d for %s", id, job)
		}
		eqsrc[id] = v
		out.titles[job] = map[uint16]GMPackageGift{}
	}
	ids := []uint32{}
	for id := range stk {
		if id >= 490719077 && id <= 490719597 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		v, e := a.Tokens(stk[id])
		if e != nil {
			continue
		}
		k := section(v, "[stackable type]")
		p := section(v, "[random title enchant]")
		if len(k) < 2 || k[0].Text != "[auto enchant]" || len(p) != 1 || p[0].Type != 0 || p[0].Value <= 0 || p[0].Value > 65535 {
			continue
		}
		r, ok := pool[uint16(p[0].Value)]
		if !ok {
			continue
		}
		target := gmTitleTemplate[r.job]
		if target == 0 {
			continue
		}
		allowed := false
		for _, x := range section(v, "[bead limited usable item]") {
			allowed = allowed || x.Type == 0 && uint32(x.Value) == target
		}
		if !allowed || !titleEnchantJob(v, r.job) {
			continue
		}
		gift := GMPackageGift{Template: target, Kind: "[title name]", Skill: r.skill, Pool: uint16(p[0].Value), Index: r.index}
		if prev, ok := out.titles[r.job][r.skill]; ok && prev != gift {
			return nil, fmt.Errorf("ambiguous deterministic title %s/%d", r.job, r.skill)
		}
		out.titles[r.job][r.skill] = gift
	}
	for k, skill := range gmSupportAwake {
		if _, ok := out.titles[k.job][skill]; !ok {
			return nil, fmt.Errorf("missing support awakening title %s/%d", k.job, skill)
		}
	}
	const jade = 400410181
	v, e := a.Tokens(eq[jade])
	if e != nil {
		return nil, e
	}
	if !roadInts(section(v, "[rarity]"), 4) {
		return nil, fmt.Errorf("real jade rarity mismatch")
	}
	kind, slots := section(v, "[equipment type]"), section(v, "[mounting slot]")
	if len(kind) == 0 || kind[0].Text != "[odd]" || len(slots) != 1 || slots[0].Text != "[real]" {
		return nil, fmt.Errorf("real jade kind mismatch")
	}
	const base = "etc/gcontents/200618_miangdevilpalace/"
	v, e = a.Tokens(base + "miangdevilpalacecompounddata.etc")
	if e != nil {
		return nil, e
	}
	verified := false
	for i := 0; i+2 < len(v); i++ {
		if v[i].Type == 0 && v[i].Value == jade && v[i+1].Text == "trade" && v[i+2].Type == 0 && v[i+2].Value == 4 {
			verified = true
		}
	}
	if !verified {
		return nil, fmt.Errorf("jade four-slot native recipe absent")
	}
	v, e = a.Tokens(base + "odddata.etc")
	if e != nil {
		return nil, e
	}
	real := section(v, "[real odd data]")
	for id, name := range map[byte]string{6: "skill attack bonus amplify", 15: "buffer buff equipment damage", 16: "buffer buff equipment damage rate"} {
		i := 10 * (int(id) - 1)
		if i+10 > len(real) || real[i].Text != name || real[i+1].Text != "[real]" || real[i+3].Type != 0 || real[i+3].Value <= 0 || real[i+3].Value > 127 {
			return nil, fmt.Errorf("native odd rule mismatch %d", id)
		}
		out.jades[id] = GMPackageGift{Template: jade, Kind: "[odd]", OddType: id, OddMax: byte(real[i+3].Value)}
	}
	if len(out.jades) != 3 {
		return nil, fmt.Errorf("missing jade options")
	}
	return out, nil
}
func (c *GMPackageCatalog) Plan(prof, growth byte, packageKind string) ([]GMPackageGift, error) {
	if c == nil || int(prof) >= len(c.jobs) {
		return nil, fmt.Errorf("unsupported profession")
	}
	job := strings.ToLower(c.jobs[prof])
	k := gmBranch{job, growth}
	primary, ok := c.branches[k]
	if !ok {
		return nil, fmt.Errorf("unsupported advancement %s/%d", job, growth)
	}
	awake, support := gmSupportAwake[k]
	var out []GMPackageGift
	if packageKind == "titles" || packageKind == "both" {
		v, ok := c.titles[job][primary]
		if !ok {
			return nil, fmt.Errorf("native +2 primary title missing %s/%d", job, primary)
		}
		out = append(out, v)
		if support {
			v, ok = c.titles[job][awake]
			if !ok {
				return nil, fmt.Errorf("native support title missing %s/%d", job, awake)
			}
			out = append(out, v)
		}
	}
	if packageKind == "jades" || packageKind == "both" {
		if support {
			out = append(out, c.jades[15], c.jades[16])
		} else {
			out = append(out, c.jades[6])
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("invalid GM package kind")
	}
	return out, nil
}
