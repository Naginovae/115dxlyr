package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type MarriageRules struct {
	MinimumLevel       byte
	DailyLove, MaxLove uint32
	RingTickets        map[byte]MarriageCost
	LoveItems          map[uint32]uint32
}
type MarriageCost struct{ Item, Count uint32 }

func ImportMarriage(a *pvf.Archive) (*MarriageRules, error) {
	src, e := ReadScript(a, "etc/weddingsystem.etc")
	if e != nil {
		return nil, e
	}
	scalar := func(t string) (uint32, error) {
		v := SectionTokens(src, t)
		if len(v) != 1 || v[0].Type != 0 || v[0].Value <= 0 {
			return 0, fmt.Errorf("invalid wedding %s", t)
		}
		return uint32(v[0].Value), nil
	}
	min, e := scalar("[minimum level]")
	if e != nil || min > 255 {
		return nil, fmt.Errorf("invalid wedding minimum")
	}
	daily, e := scalar("[love point]")
	if e != nil {
		return nil, e
	}
	cap, e := scalar("[max love point]")
	if e != nil || daily > cap {
		return nil, fmt.Errorf("invalid wedding love limit")
	}
	r := &MarriageRules{byte(min), daily, cap, map[byte]MarriageCost{}, map[uint32]uint32{}}
	pairs := func(tag string) ([]pvf.Token, error) {
		v := SectionTokens(src, tag)
		if len(v) == 0 || len(v)%2 != 0 {
			return nil, fmt.Errorf("invalid wedding pairs %s", tag)
		}
		for _, c := range v {
			if c.Type != 0 || c.Value <= 0 {
				return nil, fmt.Errorf("invalid wedding item pair")
			}
		}
		return v, nil
	}
	ri, e := pairs("[upgrade ring ticket]")
	if e != nil || len(ri) != 12 {
		return nil, fmt.Errorf("invalid wedding ring tiers")
	}
	// Pair zero is the base engagement gift; C1030 purchases tiers 1..5.
	for n := 1; n < len(ri)/2; n++ {
		r.RingTickets[byte(n)] = MarriageCost{uint32(ri[n*2].Value), uint32(ri[n*2+1].Value)}
	}
	li, e := pairs("[love point item]")
	if e != nil {
		return nil, e
	}
	for n := 0; n < len(li); n += 2 {
		r.LoveItems[uint32(li[n].Value)] = uint32(li[n+1].Value)
	}
	return r, nil
}
