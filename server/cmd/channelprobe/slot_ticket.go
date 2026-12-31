package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func slotTicket44(template uint32) bool {
	return characters.IsSlotTicket(template)
}

var errSlotTicketTown = errors.New("slot ticket requires town")

func slotTicketNotice(err error) string {
	switch {
	case errors.Is(err, errSlotTicketTown):
		return "请回到城镇后再使用槽位任务完成券。"
	case errors.Is(err, characters.ErrSlotTicketUsed):
		return "该槽位已开启或任务已完成，未消耗完成券。"
	case errors.Is(err, characters.ErrSlotTicketLevel):
		return "请先完成新手引导并达到完成券要求的等级。"
	default:
		return "无法使用槽位任务完成券，请检查道具和任务状态。"
	}
}

func useSlotTicket44(store *characters.Store, role characters.Role, plain []byte, tickets *catalog.UpgradeTicketCatalog, qc *catalog.QuestCatalog, inTown bool) ([]entryPacket, error) {
	if !inTown {
		return nil, errSlotTicketTown
	}
	if !permanentItems || store == nil || role.ID <= 0 || len(plain) != 16 || plain[2] != 0 || binary.LittleEndian.Uint32(plain[11:]) != 0 || plain[15] != 0 {
		return nil, fmt.Errorf("invalid slot ticket request")
	}
	item, err := store.UseSlotTicket(context.Background(), role.ID, binary.LittleEndian.Uint16(plain), binary.LittleEndian.Uint32(plain[7:]), tickets, qc)
	if err != nil {
		return nil, err
	}
	ack := make([]byte, 32)
	ack[0] = 1
	copy(ack[1:], plain[:11])
	row := gamewire.EmptyItemRecord(item.Slot)
	if item.Quantity > 0 {
		row = gamewire.StoredItemRecord(item)
	}
	return []entryPacket{
		{"slot_ticket_used", 1, 44, ack},
		{"slot_ticket_inventory", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)},
	}, nil
}
