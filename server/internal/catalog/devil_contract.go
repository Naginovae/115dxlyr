package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// These services use their own eight-slot character-premium panel. The
// selectable shop's third column is a service index, the fourth is days.
type DevilOffer struct {
	Mask        byte
	Days, Price uint32
}

type DevilContracts struct {
	Products   map[uint32]DevilOffer
	Items      map[uint32]DevilOffer
	Limits     [8]byte
	Helpers    [4]uint32
	DoubleJars map[uint32]bool
	QuestBonus uint32
}

const (
	DevilGoldCard = iota
	DevilJar
	DevilHelper
	DevilBuff
	DevilRecovery
	DevilStamina
	DevilRepair
	DevilFastJar
)

// The base cache carries the service rules. The 56.7 seasonal overlay has
// the shop but no chn_characpremium.etc and must not replace the rule file.
func ImportDevilContracts(a *pvf.Archive, shop []pvf.Token) (*DevilContracts, error) {
	cfg, err := ReadScript(a, "etc/chn_characpremium.etc")
	if err != nil {
		return nil, err
	}
	if shop == nil {
		shop, err = a.Tokens("etc/(r)cerashop.etc")
		if err != nil {
			return nil, err
		}
	}
	r := &DevilContracts{Products: map[uint32]DevilOffer{}, Items: map[uint32]DevilOffer{}, DoubleJars: map[uint32]bool{}}
	for i, tag := range []string{"[plus_goldcard]", "[lottery_onemore]", "[quest_helper]", "[buff_service]", "[recovery_hp_mp]", "[free_stamina]", "[auto_repair]", "[lottery_fastbreak]"} {
		c := section(cfg.Cells, tag)
		if len(c) < 2 || c[1].Type != 0 || c[1].Value <= 0 || c[1].Value > 255 {
			return nil, fmt.Errorf("invalid devil service %s", tag)
		}
		switch i {
		case DevilHelper:
			if len(c) != 8 || c[1].Value > 100 {
				return nil, fmt.Errorf("invalid devil quest helpers")
			}
			r.QuestBonus = uint32(c[1].Value)
			for j, h := range c[4:] {
				if h.Type != 0 || h.Value <= 0 {
					return nil, fmt.Errorf("invalid devil helper item")
				}
				r.Helpers[j] = uint32(h.Value)
			}
			r.Limits[i] = 1 // one delivery per character per day
		case DevilJar:
			for _, jar := range c[2:] {
				if jar.Type != 0 || jar.Value <= 0 {
					return nil, fmt.Errorf("invalid devil jar rule")
				}
				r.DoubleJars[uint32(jar.Value)] = true
			}
			r.Limits[i] = byte(c[1].Value)
		case DevilFastJar, DevilRecovery: // client effects, no daily charges
		default:
			r.Limits[i] = byte(c[1].Value)
		}
	}
	// The full product is absent from legacy cerashop.json. Its layout is
	// different: price in column 3, duration in column 8, not a regular pack.
	ids := [8]uint32{2681934, 2681931, 2681932, 2681933, 2681929, 2681930, 2682205, 2682206}
	singles := section(shop, "[selectable character premium]")
	if len(singles)%9 != 0 {
		return nil, fmt.Errorf("invalid character premium shop")
	}
	var mask byte
	for len(singles) > 0 {
		v := singles[:9]
		singles = singles[9:]
		if v[0].Value < 0 {
			continue
		} // non-purchasable panel header
		slot := v[2].Value
		if v[0].Type != 0 || v[0].Value <= 0 || v[1].Type != 0 || v[2].Type != 0 || slot < 0 || slot > 7 || uint32(v[1].Value) != ids[slot] ||
			mask&(1<<slot) != 0 || v[3].Type != 0 || v[3].Value <= 0 || v[4].Value != 0 || v[5].Type != 0 || v[5].Value <= 0 {
			return nil, fmt.Errorf("invalid selectable devil service %d", slot)
		}
		offer := DevilOffer{1 << slot, uint32(v[3].Value), uint32(v[5].Value)}
		mask |= offer.Mask
		r.Products[uint32(v[0].Value)] = offer
		r.Items[ids[slot]] = offer
	}
	if mask != 0xfe || len(r.Products) != 7 {
		return nil, fmt.Errorf("incomplete selectable devil services")
	}
	pkg := section(shop, "[charac premium package]")
	if len(pkg) != 9 || pkg[0].Value != 103156 || pkg[1].Value != 10007846 || pkg[2].Type != 0 || pkg[2].Value <= 0 || pkg[4].Value != 0 || pkg[6].Value != 1 || pkg[7].Value != 30 {
		return nil, fmt.Errorf("invalid devil premium package")
	}
	full := DevilOffer{255, uint32(pkg[7].Value), uint32(pkg[2].Value)}
	r.Products[uint32(pkg[0].Value)] = full
	r.Items[uint32(pkg[1].Value)] = full
	// Old physical grants. Both package scripts contain the eight services
	// once; use their own certified terms instead of opening eight 7-day rows.
	r.Items[2682006] = DevilOffer{Mask: 255, Days: 60}
	r.Items[ids[0]] = DevilOffer{Mask: 1, Days: 7}
	return r, nil
}
