package catalog

import (
	"fmt"
	"time"
)

type DisguiseForm567 struct {
	Kind    byte
	Form    uint32
	Seconds int
}
type DisguiseToy567 struct {
	Forms      []DisguiseForm567
	CooldownMS int
	Script     Script
}

func ParseDisguiseToy567(s Script) (DisguiseToy567, error) {
	out := DisguiseToy567{Script: s}
	act := section(s.Cells, "[action type]")
	kind := section(s.Cells, "[stackable type]")
	names := section(s.Cells, "[string data]")
	vals := section(s.Cells, "[int data]")
	if len(act) != 1 || act[0].Text != "[disguise skin]" || len(kind) < 2 || kind[0].Text != "[disguise]" && kind[0].Text != "[random disguise]" || len(names) == 0 || len(vals) == 0 || len(vals)%2 != 0 || len(names) != 1 && len(names)*2 != len(vals) || kind[0].Text == "[disguise]" && len(names) != 1 {
		return out, fmt.Errorf("not a valid collected disguise")
	}
	for i := 0; i < len(vals)/2; i++ {
		name := names[0]
		if len(names) > 1 {
			name = names[i]
		}
		var k byte
		switch name.Text {
		case "npc":
			k = 1
		case "monster":
			k = 2
		case "creature":
			k = 3
		default:
			return out, fmt.Errorf("unknown disguise kind")
		}
		f, seconds := vals[i*2], vals[i*2+1]
		if name.Type != 6 || f.Type != 0 || f.Value <= 0 || seconds.Type != 0 || seconds.Value <= 0 || seconds.Value > 2147483 {
			return out, fmt.Errorf("invalid disguise form")
		}
		out.Forms = append(out.Forms, DisguiseForm567{k, uint32(f.Value), int(seconds.Value)})
	}
	if v := section(s.Cells, "[cool time]"); len(v) > 0 {
		if len(v) != 1 || v[0].Type != 0 || v[0].Value < 0 {
			return out, fmt.Errorf("invalid disguise cooldown")
		}
		out.CooldownMS = int(v[0].Value)
	}
	return out, nil
}
func (t *UpgradeTicketCatalog) DisguiseToy567(id uint32) (DisguiseToy567, error) {
	s, e := t.StackableScript(id)
	if e != nil {
		return DisguiseToy567{}, e
	}
	return ParseDisguiseToy567(s)
}
func (t *UpgradeTicketCatalog) CheckDisguiseRegistration567(item uint32, level int, job string, n uint32, state []byte, now time.Time) (DisguiseToy567, error) {
	r, e := t.DisguiseToy567(item)
	if e != nil {
		return r, e
	}
	// Legacy C# metadata treats need-material and purchase-limit as shop acquisition metadata, not an extra registration debit once the item is owned. Validate row shape before passing it to the shared checker.
	mat := section(r.Script.Cells, "[need material]")
	if len(mat)%2 != 0 {
		return r, fmt.Errorf("invalid disguise shop material metadata")
	}
	for _, m := range mat {
		if m.Type != 0 || m.Value <= 0 {
			return r, fmt.Errorf("invalid disguise shop material metadata")
		}
	}
	// Validated conversion metadata and native presentation fields are not
	// gameplay effects; the generic guard handles minimum level/job/expiry.
	skipTags := map[string]bool{"[string data]": true, "[int data]": true, "[reusable disguise]": true, "[skin cargo text]": true, "[disguise appendage]": true, "[disable preview design]": true}
	sc := r.Script
	sc.Cells = nil
	skip := false
	for _, v := range r.Script.Cells {
		if v.Type == 3 {
			skip = skipTags[v.Text]
			if v.Text == "[/string data]" || v.Text == "[/int data]" || v.Text == "[/disguise appendage]" {
				skip = false
				continue
			}
		}
		if !skip {
			sc.Cells = append(sc.Cells, v)
		}
	}
	if e = t.CheckStackableEligibility(sc, level, job, n, state, now); e != nil {
		return r, e
	}
	return r, nil
}
func (r DisguiseToy567) Form(kind byte, id uint32) (DisguiseForm567, bool) {
	for _, f := range r.Forms {
		if f.Kind == kind && f.Form == id {
			return f, true
		}
	}
	return DisguiseForm567{}, false
}
func (r DisguiseToy567) Eligible(level int, job string) bool {
	v := section(r.Script.Cells, "[minimum level]")
	if len(v) != 1 || int(v[0].Value) > level {
		return false
	}
	jobs := section(r.Script.Cells, "[usable job]")
	if len(jobs) == 0 {
		return true
	}
	for _, j := range jobs {
		if j.Text == "[all]" || j.Text == job {
			return true
		}
	}
	return false
}
