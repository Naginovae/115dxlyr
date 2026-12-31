package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func isOdysseyShop567(body []byte) bool {
	return len(body) >= 12 && binary.LittleEndian.Uint32(body[8:]) == catalog.OdysseyShopID567
}

func isOdysseyShopQuery567(id uint32) bool {
	return id == catalog.OdysseyShopNPC567 || id == catalog.OdysseyShopID567 || id == catalog.OdysseyStamina567
}

func odysseyCounts567(store *characters.Store, role int64, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	return sendOdysseyCounts567(store, role, true, send, event)
}

func sendOdysseyCounts567(store *characters.Store, role int64, query bool, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	n, err := store.OdysseyStaminaBought567(context.Background(), role)
	if err != nil {
		event(map[string]any{"kind": "odyssey_shop_count_error", "role": role, "error": err.Error()})
		return !query || send(1, 707, characters.Refusal()) == nil
	}
	// Character accumulation belongs to the first slotted group. The
	// separate carry-over field stays at zero. N1569 has no success byte.
	g := gamewire.ShopPurchaseGroup{Kind: 0}
	if n > 0 {
		g.Slotted = []gamewire.ShopPurchaseRecord{{ItemID: catalog.OdysseyStamina567, SlotValue: n}}
	}
	p := gamewire.ShopPurchaseCounts([]gamewire.ShopPurchaseGroup{g})
	if query {
		return send(1, 707, p) == nil
	}
	return send(0, 1569, p[1:]) == nil
}

type odysseyShopSession567 struct {
	receipts [64]struct {
		role int64
		seq  uint16
		req  characters.BuyRequest
		ack  []byte
	}
	next int
}

func odysseyBuyRefusal567(err error) string {
	var missing *characters.MissingMaterialError
	switch {
	case errors.Is(err, characters.ErrOdysseyShopRole567):
		return "请使用奥德赛角色或已毕业的奥德赛角色兑换。"
	case errors.Is(err, characters.ErrOdysseyShopLimit567):
		return "奥德赛抗疲劳秘药每角色累计限购3个，两种兑换方式共用次数。"
	case errors.As(err, &missing):
		name := "未开启的对应自选礼盒"
		switch missing.Template {
		case catalog.OdysseyGold567:
			name = "奥德赛金币"
		case catalog.OdysseySilver567:
			name = "奥德赛银币"
		}
		return fmt.Sprintf("%s不足，需要%d个，当前有%d个。", name, missing.Need, missing.Have)
	case strings.Contains(err.Error(), "bag full"), strings.Contains(err.Error(), "stack quantity"):
		return "请整理消耗品栏后再兑换，材料未扣除。"
	}
	return "奥德赛商店兑换失败，请在城镇内重新选择商品和数量。"
}

func (s *odysseyShopSession567) buy(store *characters.Store, role characters.Role, shop catalog.OdysseyShop567, body []byte, seq uint16, town bool, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	ctx := context.Background()
	r, err := characters.DecodeOdysseyBuy567(body)
	log := map[string]any{"kind": "odyssey_shop_purchase", "role": role.ID, "slot": r.Slot, "item": r.Template, "packs": r.Quantity, "sequence": seq, "npc": r.NPC, "mode": r.PacketType}
	offer, ok := shop.Offer(r.Slot, r.Template)
	if err == nil && (!town || !ok) {
		err = fmt.Errorf("unavailable Odyssey shop or row")
	}
	var ack []byte
	if err == nil {
		for _, receipt := range s.receipts {
			if receipt.role == role.ID && receipt.seq == seq && receipt.ack != nil {
				if receipt.req != r {
					err = fmt.Errorf("conflicting Odyssey purchase sequence")
				} else {
					ack = receipt.ack
				}
				break
			}
		}
	}
	log["replayed"] = ack != nil
	if err == nil && ack == nil {
		var secondary, cash, gold uint32
		var item characters.Item
		secondary, err = store.SecondaryCurrency(ctx, role.ID)
		if err == nil {
			cash, err = store.StoredCera(ctx, role.ID)
		}
		if err == nil {
			item, gold, err = store.BuyOdyssey567(ctx, role.ID, shop, r)
		}
		if err == nil {
			// S21 reports the quantity just purchased. N13 below restores
			// the actual merged total and the remaining material stack.
			item.Quantity = r.Quantity * offer.Units
			ack = gamewire.BoughtItem(gold, item, secondary, cash)
			rec := &s.receipts[s.next]
			rec.role, rec.seq, rec.req, rec.ack = role.ID, seq, r, ack
			s.next = (s.next + 1) % len(s.receipts)
			log["units"], log["cost_item"], log["spent"] = item.Quantity, offer.Cost.Template, r.Quantity*offer.Cost.Amount
		}
	}
	if err != nil {
		log["kind"], log["error"] = "odyssey_shop_rejected", err.Error()
		event(log)
		if send(1, 21, characters.Refusal()) != nil {
			return false
		}
		msg, e := gamewire.SystemNotice(uint16(role.ID), odysseyBuyRefusal567(err))
		return e != nil || send(0, 12, msg) == nil
	}
	event(log)
	if send(1, 21, ack) != nil {
		return false
	}
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return false
	}
	gold, err := store.Gold(ctx, role.ID)
	if err != nil || send(0, 13, gamewire.MainInventorySnapshot(items, gold)) != nil {
		return false
	}
	return offer.Limit == 0 || sendOdysseyCounts567(store, role.ID, false, send, event)
}
