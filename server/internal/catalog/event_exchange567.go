package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

const EventExchangeSource567 = "cb5f026e199af1af3602ea362f4c43be6a293707293973f9f7d4890baf1f7cb4"
const DestinyExchangeShop567 uint32 = 400001612
const PrimevalExchangeSeria567 uint32 = 400001621
const PrimevalExchangeTown567 uint32 = 400001622
const PrimevalEmptyShop567 uint32 = 400001625
const DestinyExchangeCoin567 uint32 = 490043849
const PrimevalExchangeCoin567 uint32 = 490044370

type eventExchangeSource567 struct {
	Path, SHA string
	Shop      bool
}
type EventExchangeOffer567 struct {
	Shop, NPC, Slot, Template, Currency, Cost, Limit uint32
	Weekly                                           bool
	Item                                             Item
}
type EventExchangeRules567 struct {
	Items  map[uint32]Item
	Offers map[uint32][]EventExchangeOffer567
	valid  map[uint32]bool
}

func EventExchangeShop567(id uint32) bool {
	return id == DestinyExchangeShop567 || id == PrimevalExchangeSeria567 || id == PrimevalExchangeTown567 || id == PrimevalEmptyShop567
}
func EventExchangeCurrency567(id uint32) bool {
	return id == DestinyExchangeCoin567 || id == PrimevalExchangeCoin567
}
func (r *EventExchangeRules567) Ready(id uint32) bool { return r != nil && r.valid[id] }
func (r *EventExchangeRules567) MarkReady(id uint32) error {
	for _, rows := range r.Offers {
		for _, row := range rows {
			if row.Template == id {
				r.valid[id] = true
				return nil
			}
		}
	}
	return fmt.Errorf("item absent from source shop")
}
func (r *EventExchangeRules567) Offer(shop, npc, slot, template uint32) (EventExchangeOffer567, bool) {
	if r != nil {
		for _, o := range r.Offers[shop] {
			if o.NPC == npc && o.Slot == slot && o.Template == template {
				return o, true
			}
		}
	}
	return EventExchangeOffer567{}, false
}
func (r *EventExchangeRules567) OnQuery(id uint32) bool {
	if EventExchangeShop567(id) {
		return true
	}
	if r != nil {
		for _, rows := range r.Offers {
			for _, v := range rows {
				if v.NPC == id || v.Template == id {
					return true
				}
			}
		}
	}
	return false
}

// The purchase-only suffix is not a second consumable action cost. Strip it
// only for the proved actual event-shop outputs, never a generic item script.
func EventExchangeUseScript567(it Item) Script {
	s := it.Source
	var c []pvf.Token
	for i := 0; i < len(s.Cells); i++ {
		v := s.Cells[i]
		if v.Type == 3 && (v.Text == "[need material]" || v.Text == "[purchase limit]") {
			end := "[/" + v.Text[1:]
			for i+1 < len(s.Cells) && s.Cells[i+1].Text != end {
				i++
			}
			if i+1 < len(s.Cells) {
				i++
			}
			continue
		}
		c = append(c, v)
	}
	s.Cells = c
	return s
}
func ImportEventExchange567(a *pvf.Archive) (*EventExchangeRules567, error) {
	if a == nil || a.Snapshot().Checksum != EventExchangeSource567 || a.PermanentItems() {
		return nil, fmt.Errorf("expected original current 567 exchange source")
	}
	r := &EventExchangeRules567{Items: map[uint32]Item{}, Offers: map[uint32][]EventExchangeOffer567{}, valid: map[uint32]bool{}}
	scripts := map[uint32]Script{}
	for id, def := range eventExchangeSources567 {
		s, e := ReadScript(a, def.Path)
		if e != nil {
			return nil, e
		}
		if s.SHA256 != def.SHA {
			return nil, fmt.Errorf("event offer source digest mismatch: %d", id)
		}
		scripts[id] = s
		if def.Shop {
			continue
		}
		s.Cells = pvf.PermanentItemTokens(s.Cells)
		if strings.HasSuffix(def.Path, ".stk") {
			item, e := ProjectBoxItem(id, s, true)
			if e != nil {
				return nil, e
			}
			r.Items[id] = item
		} else {
			c := section(s.Cells, "[equipment type]")
			if len(c) < 1 || c[0].Type != 6 {
				return nil, fmt.Errorf("event equipment source missing type")
			}
			item := Item{ID: id, Kind: c[0].Text, Source: s}
			if d := section(s.Cells, "[durability]"); len(d) == 1 && d[0].Type == 0 && d[0].Value >= 0 && d[0].Value <= 65535 {
				item.Durability = uint16(d[0].Value)
			}
			r.Items[id] = item
		}
	}
	for _, id := range []uint32{DestinyExchangeCoin567, PrimevalExchangeCoin567} {
		it := r.Items[id]
		if it.Kind != "[material]" || !roadInts(section(it.Source.Cells, "[stack in account inventory]"), 1) {
			return nil, fmt.Errorf("invalid event account currency %d", id)
		}
	}
	for _, shop := range []uint32{DestinyExchangeShop567, PrimevalExchangeSeria567, PrimevalExchangeTown567, PrimevalEmptyShop567} {
		s := scripts[shop]
		npc := section(s.Cells, "[NPC]")
		if len(npc) != 1 || npc[0].Type != 0 || npc[0].Value <= 0 {
			return nil, fmt.Errorf("invalid event NPC")
		}
		cur := PrimevalExchangeCoin567
		if shop == DestinyExchangeShop567 {
			cur = DestinyExchangeCoin567
		}
		var rows []EventExchangeOffer567
		slots := map[uint32]bool{}
		for i := 0; i < len(s.Cells); i++ {
			if s.Cells[i].Text != "[item]" {
				continue
			}
			if i+4 >= len(s.Cells) || s.Cells[i+1].Type != 0 || s.Cells[i+2].Text != "[index]" || s.Cells[i+3].Type != 0 || s.Cells[i+4].Text != "[/item]" {
				return nil, fmt.Errorf("invalid event item row")
			}
			slot, id := uint32(s.Cells[i+1].Value), uint32(s.Cells[i+3].Value)
			if slots[slot] {
				return nil, fmt.Errorf("duplicate event shop slot")
			}
			slots[slot] = true
			it, ok := r.Items[id]
			if !ok || !it.Stackable {
				return nil, fmt.Errorf("missing source shop product %d", id)
			}
			price := section(it.Source.Cells, "[price]")
			if len(price) != 0 {
				return nil, fmt.Errorf("unexpected gold price")
			}
			cost, e := ShopMaterialCost(it.Source)
			if e != nil || len(cost) != 1 || cost[0].Template != cur || cost[0].Amount == 0 {
				return nil, fmt.Errorf("invalid event purchase cost %d", id)
			}
			v := EventExchangeOffer567{Shop: shop, NPC: uint32(npc[0].Value), Slot: slot, Template: id, Currency: cur, Cost: cost[0].Amount, Item: it}
			limit := section(it.Source.Cells, "[purchase limit]")
			if len(limit) > 0 {
				if len(limit) != 3 || limit[0].Text != "integration" || limit[2].Type != 0 || limit[2].Value <= 0 {
					return nil, fmt.Errorf("invalid account exchange limit")
				}
				switch limit[1].Text {
				case "weekly":
					v.Weekly = true
				case "accumulate":
				default:
					return nil, fmt.Errorf("unknown event quota")
				}
				v.Limit = uint32(limit[2].Value)
			}
			rows = append(rows, v)
		}
		expected := 8
		if shop == DestinyExchangeShop567 {
			expected = 7
		} else if shop == PrimevalEmptyShop567 {
			expected = 0
		}
		if len(rows) != expected {
			return nil, fmt.Errorf("invalid event shop %d row count", shop)
		}
		if expected != 0 && !roadInts(section(s.Cells, "[show inventory item on itemshop]"), int32(cur)) {
			return nil, fmt.Errorf("invalid currency display")
		}
		r.Offers[shop] = rows
	}
	a1, a2 := r.Offers[PrimevalExchangeSeria567], r.Offers[PrimevalExchangeTown567]
	for i, v := range a1 {
		w := a2[i]
		if v.Slot != w.Slot || v.Template != w.Template || v.Currency != w.Currency || v.Cost != w.Cost || v.Limit != w.Limit || v.Weekly != w.Weekly {
			return nil, fmt.Errorf("primeval stores differ")
		}
	}
	return r, nil
}

func (r *EventExchangeRules567) IsProduct(id uint32) bool {
	for _, rows := range r.Offers {
		for _, v := range rows {
			if v.Template == id {
				return true
			}
		}
	}
	return false
}
