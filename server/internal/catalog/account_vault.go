package catalog

import (
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"strings"
)

type AccountVaultTier struct {
	Capacity            uint16
	GoldLimit           uint32
	Material            int32
	MaterialCount, Cost uint32
	Ticket              int32
}
type AccountVaultRules struct {
	RequiredLevel byte
	Tiers         []AccountVaultTier
}

func ImportAccountVault(a *pvf.Archive) (*AccountVaultRules, error) {
	s, e := ReadScript(a, "etc/accountcargo.etc")
	if e != nil {
		return nil, e
	}
	l, t := SectionTokens(s, "[required level]"), SectionTokens(s, "[upgrade info]")
	if len(l) != 1 || l[0].Type != 0 || l[0].Value < 1 || l[0].Value > 255 || len(t) == 0 || len(t)%6 != 0 {
		return nil, fmt.Errorf("invalid account vault catalog")
	}
	r := &AccountVaultRules{RequiredLevel: byte(l[0].Value)}
	for i := 0; i < len(t); i += 6 {
		for j := 0; j < 6; j++ {
			if t[i+j].Type != 0 {
				return nil, fmt.Errorf("invalid account vault tier")
			}
		}
		v := t[i : i+6]
		if v[0].Value < 1 || v[0].Value > 32767 || v[1].Value < 0 || v[3].Value < 0 || v[4].Value < 0 || len(r.Tiers) > 0 && v[0].Value <= int32(r.Tiers[len(r.Tiers)-1].Capacity) {
			return nil, fmt.Errorf("invalid account vault tier values")
		}
		r.Tiers = append(r.Tiers, AccountVaultTier{uint16(v[0].Value), uint32(v[1].Value), v[2].Value, uint32(v[3].Value), uint32(v[4].Value), v[5].Value})
	}
	return r, nil
}
func (r *AccountVaultRules) Tier(cap uint16) (AccountVaultTier, bool) {
	if r != nil {
		for _, t := range r.Tiers {
			if t.Capacity == cap {
				return t, true
			}
		}
	}
	return AccountVaultTier{}, false
}
func (r *AccountVaultRules) Next(cap uint16) (AccountVaultTier, bool) {
	if r == nil {
		return AccountVaultTier{}, false
	}
	for i, t := range r.Tiers {
		if cap == 0 && i == 0 || i > 0 && r.Tiers[i-1].Capacity == cap {
			return t, true
		}
	}
	return AccountVaultTier{}, false
}
func (r *AccountVaultRules) Max() uint16 {
	if r == nil || len(r.Tiers) == 0 {
		return 0
	}
	return r.Tiers[len(r.Tiers)-1].Capacity
}
func AccountVaultAllows(d Item, state []byte) bool {
	for _, c := range d.Source.Cells {
		if c.Type == 3 && (c.Text == "[cannot store]" || c.Text == "[cannot put in cargo]") {
			return false
		}
	}
	if strings.HasSuffix(d.Kind, " avatar]") || d.Kind == "[odd]" || d.Kind == "[creature]" || strings.HasPrefix(d.Kind, "[artifact ") || d.Kind == "[quest]" {
		return false
	}
	if !d.Stackable && len(state) == 212 && binary.LittleEndian.Uint32(state[208:]) != 0 {
		return false
	}
	attach, limit := SectionTokens(d.Source, "[attach type]"), SectionTokens(d.Source, "[trade limit]")
	accountLimit := len(limit) == 2 && limit[0].Type == 0 && limit[0].Value > 0 && limit[1].Type == 6 && (limit[1].Text == "[account]" || limit[1].Text == "[account equipped not trade]")
	if len(attach) == 0 {
		return accountLimit || d.Stackable && len(limit) == 0
	}
	if len(attach) != 1 || attach[0].Type != 6 {
		return false
	}
	k := attach[0].Text
	return k == "[account]" || k == "[free]" || !d.Stackable && k == "[account equipped not trade]" || k == "[trade]" && accountLimit || !d.Stackable && k == "[sealing]" && len(state) == 212 && state[13] != 0
}
