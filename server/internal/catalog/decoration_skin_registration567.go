package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"time"
)

// DecorationSkinRegistration567 accepts only the current permanent [account]
// spray and teleport registration consumables. Other skin families are
// intentionally handled by their own owners.
type DecorationSkinRegistration567 struct {
	Category byte
	Skin     uint32
}

func (c *DecorationSkinCatalog567) Registration(script Script) (DecorationSkinRegistration567, bool) {
	var r DecorationSkinRegistration567
	if c == nil {
		return r, false
	}
	act := section(script.Cells, "[action type]")
	if len(act) != 2 || act[0].Type != 6 || act[0].Text != "[add skin storage]" || act[1].Type != 0 || act[1].Value <= 0 {
		return r, false
	}
	id := uint32(act[1].Value)
	f, ok := c.Family(id)
	if !ok || f != 7 && f != 8 {
		return r, false
	}
	r.Category, r.Skin = f, id
	return r, true
}
func (c *DecorationSkinCatalog567) CheckRegistration(tickets *UpgradeTicketCatalog, script Script, level int, job string, quantity uint32, state []byte, now time.Time) (DecorationSkinRegistration567, error) {
	r, ok := c.Registration(script)
	if !ok || r.Skin == c.Defaults[r.Category] {
		return r, fmt.Errorf("not a non-default decoration skin")
	}
	kind := section(script.Cells, "[stackable type]")
	target := section(script.Cells, "[action target]")
	expiry := section(script.Cells, "[action expiration info]")
	if len(kind) < 2 || kind[0].Text != "[waste]" || len(target) != 1 || target[0].Type != 6 || target[0].Text != "[account]" || len(expiry) != 1 || expiry[0].Type != 6 || expiry[0].Text != "[unlimit]" {
		return r, fmt.Errorf("invalid decoration registration eligibility")
	}
	if tickets == nil {
		return r, fmt.Errorf("missing item catalog")
	}
	// The audited action metadata is cosmetic only. Remove these three
	// validated sections from the generic stackable validator's input.
	cleaned := script
	cleaned.Cells = nil
	skip := false
	for _, t := range script.Cells {
		if t.Type == 3 {
			skip = t.Text == "[action target]" || t.Text == "[action expiration info]"
			if t.Text == "[/action target]" || t.Text == "[/action expiration info]" {
				skip = false
				continue
			}
		}
		if !skip {
			cleaned.Cells = append(cleaned.Cells, pvf.Token(t))
		}
	}
	if e := tickets.CheckStackableEligibility(cleaned, level, job, quantity, state, now); e != nil {
		return r, e
	}
	return r, nil
}
