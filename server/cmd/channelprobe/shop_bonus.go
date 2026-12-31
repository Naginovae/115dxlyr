package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"errors"
	"fmt"
	"slices"
)

const danjinEventCN = 2636

type danjinBonusTable map[uint32]uint32 // commodity -> notebooks and keys per pack

// Only direct [bonus item] tuples for the CN Danjin speed potion are part
// of the price. Happy-token tiers and purchase-count events are unrelated.
func loadDanjinBonuses(a *pvf.Archive, shop catalog.CeraShop) (danjinBonusTable, error) {
	if a == nil {
		return nil, nil
	}
	s, err := catalog.ResolveScript(a, "etc/chn_cerashop_multibonus.etc")
	if errors.Is(err, pvf.ErrFileNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	table := make(danjinBonusTable)
	for i, tag := range s.Cells {
		if tag.Type != 3 || tag.Text != "[bonus item]" || i+1 >= len(s.Cells) {
			continue
		}
		v := s.Cells[i+1:]
		commodity := uint32(v[0].Value)
		product, found := shop.Product(commodity)
		if !found || product.ItemID != catalog.DanjinSpeed {
			continue
		}
		if len(v) < 6 || v[5].Type != 3 || v[5].Text != "[/bonus item]" ||
			v[1].Value != 490711261 || v[3].Value != 490711262 || v[2].Value != v[4].Value ||
			uint32(v[2].Value) != product.Count || table[commodity] != 0 {
			return nil, fmt.Errorf("invalid Danjin bonus for commodity %d", commodity)
		}
		for _, x := range v[:5] {
			if x.Type != 0 || x.Value <= 0 {
				return nil, fmt.Errorf("invalid bonus field for commodity %d", commodity)
			}
		}
		table[commodity] = product.Count
	}
	return table, nil
}

func (t danjinBonusTable) quote(p catalog.CeraShopProduct, q shopQuote) ([]characters.ShopBonus, error) {
	if p.ItemID != catalog.DanjinSpeed {
		return nil, nil
	}
	perPack := t[p.CommodityID]
	if perPack == 0 || q.units == 0 || uint64(perPack)*uint64(q.packs) != uint64(q.units) {
		return nil, fmt.Errorf("missing Danjin bonus for %d", p.CommodityID)
	}
	return []characters.ShopBonus{
		{Template: 490711261, Count: q.units, Kind: "[random upgradable legacy]"},
		{Template: 490711262, Count: q.units, Kind: "[material]"},
	}, nil
}

func danjinOpenEvents(ids []uint16) []uint16 {
	if slices.Contains(ids, danjinEventCN) {
		return ids
	}
	return append(slices.Clone(ids), danjinEventCN)
}

func shopPurchaseAck(commodity, packs uint32, bonuses []characters.ShopBonus) []byte {
	var gifts []gamewire.CeraRewardRow
	for _, b := range bonuses {
		gifts = append(gifts, gamewire.CeraRewardRow{ItemID: b.Template, Count: b.Count})
	}
	return gamewire.CeraPurchaseAck(gamewire.CeraCategoryAll, commodity, packs, gifts)
}
