package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

const championshipNPC567 = catalog.ChampionshipNPC567

// The optional December supplement supplies the 42 models missing from
// the base equipment archive. Publish them as one unit after verifying all
// categories. Repeated categories share the same physical model.
func bindChampionshipAvatars567(c catalog.AvatarBoxes, h *historyChoices567, a *pvf.Archive, g *catalog.Gameplay) error {
	if h == nil {
		return nil
	}
	if a == nil || !a.PermanentItems() || g == nil || h.tickets == nil || h.eq == nil || c.Items == nil {
		return fmt.Errorf("missing championship avatar catalog")
	}
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		return err
	}
	added := map[uint32]catalog.Item{}
	choices := map[uint32]catalog.AvatarChoiceItem{}
	pending := historyChoices567{plans: map[uint32]singleSelection{}, items: map[uint32]catalog.Item{}, tickets: h.tickets}
	for id, kind := range map[uint32]string{490044749: "[weapon avatar]", 490044750: "[face avatar]", 490044751: "[waist avatar]"} {
		if err = pending.add(id); err != nil {
			return err
		}
		plan := pending.plans[id]
		if plan.mode != 0 || len(plan.groups) != 16 {
			return fmt.Errorf("unexpected championship selector %d", id)
		}
		for _, group := range plan.groups {
			if group.Group != "[avatar]" || len(group.Rows) != 1 {
				return fmt.Errorf("invalid championship category %d", id)
			}
			template := uint32(group.Rows[0][0])
			item, ok := lookup.Item(template)
			if !ok {
				continue
			}
			if item.Kind != kind || item.Stackable {
				return fmt.Errorf("wrong championship avatar type %d", template)
			}
			opts, e := h.eq.AvatarOptions(item)
			if e != nil || len(opts) == 0 {
				return fmt.Errorf("invalid championship avatar options %d: %v", template, e)
			}
			added[template] = item
			choices[template] = catalog.AvatarChoiceItem{Item: item, Options: opts}
		}
	}
	if len(added) == 0 {
		return nil
	}
	if err = h.eq.RegisterChampionshipAvatars567(added); err != nil {
		return err
	}
	h.tickets.RegisterSeason567(g, added, nil)
	for id, it := range choices {
		c.Items[id] = it
	}
	for id, plan := range pending.plans {
		h.plans[id], h.items[id] = plan, pending.items[id]
	}
	return nil
}

func isChampionshipShop567(p []byte) bool {
	return len(p) >= 12 && binary.LittleEndian.Uint32(p[8:]) == catalog.ChampionshipShop567
}

type championshipReceipt567 struct {
	role int64
	seq  uint16
	req  characters.BuyRequest
	ack  []byte
}
type championshipShopSession567 struct {
	receipts [64]championshipReceipt567
	next     int
}

func championshipCounts567(store *characters.Store, role int64, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	return sendChampionshipCounts567(store, role, true, send, event)
}

func sendChampionshipCounts567(store *characters.Store, role int64, query bool, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	rows, err := store.ChampionshipCounts567(context.Background(), role)
	if err != nil {
		event(map[string]any{"kind": "championship_shop_count_error", "role": role, "error": err.Error()})
		return !query || send(1, 707, characters.Refusal()) == nil
	}
	// [integration] is the third group. Each row carries the purchased
	// quantity in the slot field and zero carry. N1569 omits the C707 flag.
	g := gamewire.ShopPurchaseGroup{Kind: 3}
	for _, r := range rows {
		g.Slotted = append(g.Slotted, gamewire.ShopPurchaseRecord{ItemID: r.Template, SlotValue: r.Spent})
	}
	p := gamewire.ShopPurchaseCounts([]gamewire.ShopPurchaseGroup{g})
	if query {
		return send(1, 707, p) == nil
	}
	return send(0, 1569, p[1:]) == nil
}

// C21(36) uses the existing C21 reply with authoritative gold, secondary
// currency and cash balance. Only retransmissions reuse a receipt. Two
// separate clicks on the same item have distinct frame sequences.
func (s *championshipShopSession567) buy(store *characters.Store, role characters.Role, tickets *catalog.UpgradeTicketCatalog, plain []byte, seq uint16, town bool, now time.Time, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	ctx := context.Background()
	r, err := characters.DecodeChampionshipBuy567(plain)
	log := map[string]any{"kind": "championship_shop_purchase", "role": role.ID, "item": r.Template, "quantity": r.Quantity, "slot": r.Slot, "sequence": seq}
	var ack []byte
	if err == nil && (!town || !championshipAt567(now).Active) {
		err = fmt.Errorf("championship shop not open in this location or period")
	}
	if err == nil {
		for _, v := range s.receipts {
			if v.role == role.ID && v.seq == seq && v.ack != nil {
				if v.req != r {
					err = fmt.Errorf("conflicting championship purchase sequence")
				} else {
					ack = v.ack
				}
				break
			}
		}
	}
	replay := ack != nil
	if err == nil && !replay {
		var secondary, cash, gold uint32
		var item characters.PurchasedItem
		secondary, err = store.SecondaryCurrency(ctx, role.ID)
		if err == nil {
			cash, err = store.StoredCera(ctx, role.ID)
		}
		if err == nil {
			item, gold, err = store.BuyChampionship567(ctx, role, tickets, r)
		}
		if err == nil {
			ack = gamewire.BoughtItem(gold, item.Item, secondary, cash)
			s.receipts[s.next] = championshipReceipt567{role.ID, seq, r, ack}
			s.next = (s.next + 1) % len(s.receipts)
			log["spent"], log["gold"], log["bag_slot"] = item.Spent, gold, item.Item.Slot
		}
	}
	if err != nil {
		log["kind"], log["error"] = "championship_shop_rejected", err.Error()
		event(log)
		if send(1, 21, characters.Refusal()) != nil {
			return false
		}
		message := "争霸赛商店购买失败，请在活动期间于城镇内重新选择商品。"
		var missing *characters.MissingMaterialError
		switch {
		case errors.Is(err, characters.ErrSeasonQuota567):
			message = "已超过该商品的账号累计购买上限。"
		case errors.As(err, &missing):
			message = fmt.Sprintf("助威券不足，本次需要%d张，当前有%d张。", missing.Need, missing.Have)
		case strings.Contains(err.Error(), "insufficient gold"):
			message = fmt.Sprintf("金币不足，购买%d张助威券需要%d金币。", r.Quantity, 100000*r.Quantity)
		case strings.Contains(err.Error(), "bag full"):
			message = "物品栏空间不足，请整理材料栏或消耗品栏后再试。"
		}
		body, e := gamewire.SystemNotice(uint16(role.ID), message)
		return e != nil || send(0, 12, body) == nil
	}
	log["replayed"] = replay
	event(log)
	if send(1, 21, ack) != nil {
		return false
	}
	if replay || r.Slot != 0 {
		// Never leave debited materials or an older retransmitted stack in
		// the client cache. Read the current wallet and stack quantities.
		items, e := store.Items(ctx, role.ID)
		if e != nil {
			return false
		}
		gold, e := store.Gold(ctx, role.ID)
		if e != nil || send(0, 13, gamewire.MainInventorySnapshot(items, gold)) != nil {
			return false
		}
	}
	return r.Slot == 0 || sendChampionshipCounts567(store, role.ID, false, send, event)
}
