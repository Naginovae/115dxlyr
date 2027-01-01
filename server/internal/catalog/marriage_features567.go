package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type WeddingCeremonyType567 struct {
	Kind                             byte
	Gold                             uint32
	Gift                             uint32
	GiftCount                        uint32
	Ticket, TicketCount, TicketLimit uint32
}
type WeddingCeremonyRules567 struct {
	Types   map[byte]WeddingCeremonyType567
	Minutes []uint32
}

func ImportWeddingCeremony567(a *pvf.Archive) (*WeddingCeremonyRules567, error) {
	src, e := ReadScript(a, "etc/weddingsystem.etc")
	if e != nil {
		return nil, e
	}
	result := &WeddingCeremonyRules567{Types: map[byte]WeddingCeremonyType567{}}
	c := SectionTokens(src, "[ceremony]")
	if len(c) != 12 {
		return nil, fmt.Errorf("wedding ceremony table shape")
	}
	for i := 0; i < len(c); i += 4 {
		for _, v := range c[i : i+4] {
			if v.Type != 0 || v.Value < 0 {
				return nil, fmt.Errorf("wedding ceremony field")
			}
		}
		kind := c[i].Value
		if kind != int32(i/4) {
			return nil, fmt.Errorf("wedding ceremony type")
		}
		result.Types[byte(kind)] = WeddingCeremonyType567{Kind: byte(kind), Gold: uint32(c[i+1].Value)}
	}
	gifts := SectionTokens(src, "[wedding gift]")
	if len(gifts) != 9 {
		return nil, fmt.Errorf("wedding gift table shape")
	}
	for i := 0; i < len(gifts); i += 3 {
		kind := gifts[i].Value
		r, ok := result.Types[byte(kind)]
		if kind < 0 || kind > 2 || !ok || gifts[i].Type != 0 || gifts[i+1].Type != 0 || gifts[i+2].Type != 0 || gifts[i+1].Value <= 0 || gifts[i+2].Value <= 0 {
			return nil, fmt.Errorf("wedding gift fields")
		}
		r.Gift, r.GiftCount = uint32(gifts[i+1].Value), uint32(gifts[i+2].Value)
		result.Types[byte(kind)] = r
	}
	charged := SectionTokens(src, "[charged wedding ticket]")
	if len(charged) != 3 || charged[0].Type != 0 || charged[0].Value != 2 || charged[1].Type != 0 || charged[1].Value != 2683401 || charged[2].Type != 0 || charged[2].Value != 1 {
		return nil, fmt.Errorf("charged wedding ticket source changed")
	}
	item, e := ReadScript(a, "stackable/cash/chn_wedding_system/chn_mat_weddingticket.stk")
	if e != nil {
		return nil, e
	}
	kt, lim, level := SectionTokens(item, "[stackable type]"), SectionTokens(item, "[stack limit]"), SectionTokens(item, "[minimum level]")
	if len(kt) == 0 || kt[0].Text != "[material]" || len(lim) != 1 || lim[0].Value != 1000 || len(level) != 1 || level[0].Value != 1 {
		return nil, fmt.Errorf("charged wedding item type changed")
	}
	paid := result.Types[2]
	paid.Ticket = uint32(charged[1].Value)
	paid.TicketCount = 1
	paid.TicketLimit = 1000
	result.Types[2] = paid
	minutes := SectionTokens(src, "[minute selection]")
	if len(minutes) != 3 {
		return nil, fmt.Errorf("wedding scheduling table")
	}
	for _, v := range minutes {
		if v.Type != 0 || v.Value < 60 || v.Value > 3600 {
			return nil, fmt.Errorf("wedding scheduling delay")
		}
		result.Minutes = append(result.Minutes, uint32(v.Value))
	}
	return result, nil
}
func ValidateWeddingCapsule567(a *pvf.Archive) error {
	if a == nil {
		return fmt.Errorf("capsule source unavailable")
	}
	src, e := ReadScript(a, "stackable/event/chn_wedding_system_2014/chn_stk_couple_growth_capsule.stk")
	if e != nil {
		return e
	}
	kind := SectionTokens(src, "[stackable type]")
	effect := SectionTokens(src, "[increase status type]")
	min, max := SectionTokens(src, "[minimum level]"), SectionTokens(src, "[maximum level]")
	if len(kind) < 1 || kind[0].Text != "[etc]" || len(effect) != 2 || effect[0].Text != "[expUp]" || effect[1].Value != 30000 || len(min) != 1 || min[0].Value != 30 || len(max) != 1 || max[0].Value != 84 {
		return fmt.Errorf("wedding capsule source changed")
	}
	return nil
}
