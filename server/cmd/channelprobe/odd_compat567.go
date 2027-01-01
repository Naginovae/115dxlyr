package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
)

// Set once for the matching client build at startup.
var oddActorDetailEnabled567 bool

func oddInventoryPacket567(items []characters.Item) (entryPacket, error) {
	b, e := gamewire.OddInventorySnapshot(items)
	return entryPacket{"odd_inventory_restored", 0, 13, b}, e
}
func moveOddInventory567(store *characters.Store, role int64, move characters.BagMove, refresh ...func([]characters.Item) (entryPacket, error)) ([]entryPacket, error) {
	m, ok := normalizeMoveEndpoints(move)
	if !ok {
		return nil, fmt.Errorf("odd move has no item")
	}
	var snapshot entryPacket
	var detail entryPacket
	_, e := store.SwapOddEquipment(context.Background(), role, m, func(_ characters.EquipmentSwapResult, items []characters.Item) error {
		var e error
		snapshot, e = oddInventoryPacket567(items)
		if e != nil {
			return e
		}
		if len(refresh) > 0 && refresh[0] != nil {
			detail, e = refresh[0](items)
		}
		return e
	})
	if e != nil {
		return nil, e
	}
	packets := []entryPacket{{"odd_move_ack", 1, 19, gamewire.ItemMoveAck(move.FromSpace, move.FromSlot, move.ToSpace, move.ToSlot)}, snapshot}
	if detail.ID != 0 {
		packets = append(packets, detail)
	}
	return packets, nil
}

func oddDetailItems567(items []characters.Item) ([]characters.Item, error) {
	var out []characters.Item
	for _, i := range items {
		if i.Space != 47 || i.Slot < 200 {
			continue
		}
		if itemByTemplate == nil {
			return nil, fmt.Errorf("odd equipment catalog unavailable")
		}
		d, ok := itemByTemplate(i.Template)
		if !ok {
			return nil, fmt.Errorf("unknown worn odd template %d", i.Template)
		}
		if _, ok := catalog.ReadOddInventoryRule(d); !ok {
			return nil, fmt.Errorf("invalid worn odd template %d", i.Template)
		}
		out = append(out, i)
	}
	return out, nil
}
