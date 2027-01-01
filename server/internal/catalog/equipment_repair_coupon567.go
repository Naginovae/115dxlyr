package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"slices"
)

func RequireSimpleRepairCoupon567(s Script, job string, level byte) error {
	// Restrict to source repair coupons with no expiration, cooldown, dungeon
	// or alternate action. A more complex source definition needs its own
	// validated executor, not a generic free repair.
	a := section(s.Cells, "[action type]")
	k := section(s.Cells, "[stackable type]")
	if len(a) != 1 || a[0].Type != 6 || a[0].Text != "[repair coupon]" || len(k) < 1 || k[0].Type != 6 || k[0].Text != "[etc]" {
		return fmt.Errorf("not a simple repair coupon")
	}
	min := section(s.Cells, "[minimum level]")
	if len(min) != 1 || min[0].Type != 0 || int32(level) < min[0].Value {
		return fmt.Errorf("coupon level requirement")
	}
	jobs := section(s.Cells, "[usable job]")
	if len(jobs) > 0 && !slices.ContainsFunc(jobs, func(t pvf.Token) bool { return t.Type == 6 && (t.Text == job || t.Text == "[all]") }) {
		return fmt.Errorf("coupon profession requirement")
	}
	for _, t := range s.Cells {
		if t.Type != 3 {
			continue
		}
		switch t.Text {
		case "[name]", "[explain]", "[flavor text]", "[grade]", "[rarity]", "[usable job]", "[/usable job]", "[attach type]", "[minimum level]", "[icon]", "[icon marks]", "[/icon marks]", "[field image]", "[stackable type]", "[move wav]", "[action type]", "[/action type]", "[stack limit]", "[inventory quick slot group]", "[item category]", "[/item category]", "[impossible contents]", "[/impossible contents]":
			continue
		default:
			return fmt.Errorf("unsupported coupon field %s", t.Text)
		}
	}
	return nil
}
