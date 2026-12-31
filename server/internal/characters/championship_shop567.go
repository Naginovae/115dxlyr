package characters

import (
	"context"
	"fmt"

	"dnflocal/internal/catalog"
)

const championshipQuota567 = "npc:integration:accumulate:2877:20261210"

// C21(36) is restricted to the 56.7 championship shop. Keep the generic
// decoder's packet type whitelist unchanged.
func DecodeChampionshipBuy567(body []byte) (BuyRequest, error) {
	r, err := decodeBuyEnvelope(body)
	if err != nil {
		return r, err
	}
	if len(body) != 24 || r.PacketType != 36 || r.Shop != catalog.ChampionshipShop567 || r.NPC != catalog.ChampionshipNPC567 || r.Quantity == 0 {
		return r, fmt.Errorf("invalid championship purchase")
	}
	return r, nil
}

func (s *Store) BuyChampionship567(ctx context.Context, role Role, t *catalog.UpgradeTicketCatalog, r BuyRequest) (PurchasedItem, uint32, error) {
	if role.ID <= 0 || r.PacketType != 36 || r.Shop != catalog.ChampionshipShop567 || r.NPC != catalog.ChampionshipNPC567 {
		return PurchasedItem{}, 0, fmt.Errorf("invalid championship shop")
	}
	offer, limit, err := t.ChampionshipOffer567(r.Slot, r.Template)
	if err != nil {
		return PurchasedItem{}, 0, err
	}
	lo, hi, ok := StackableSlotRange(offer.Kind)
	if !ok || int32(role.Level) < offer.MinimumLevel {
		return PurchasedItem{}, 0, fmt.Errorf("invalid championship item or level")
	}
	var quota *SeasonQuota567
	if limit > 0 {
		quota = &SeasonQuota567{Commodity: r.Template, Limit: limit, Period: championshipQuota567}
	}
	return s.buyItem(ctx, role.ID, "championship567", r, offer.Price, 0, true, offer.StackLimit, lo, hi, quota, offer.PurchaseMaterials...)
}

type ChampionshipCount567 struct{ Template, Spent uint32 }

func (s *Store) ChampionshipCounts567(ctx context.Context, role int64) ([]ChampionshipCount567, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.commodity,q.spent FROM season_quota567 q JOIN characters c ON c.account=q.account WHERE c.id=? AND q.period=? ORDER BY q.commodity`, role, championshipQuota567)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChampionshipCount567
	for rows.Next() {
		var row ChampionshipCount567
		if err = rows.Scan(&row.Template, &row.Spent); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
