package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"errors"
	"fmt"
)

// The same ticket can arrive through legacy stackable use or through the
// dedicated upgrade command. Never let either path fall through to consume-only.
func handleInventoryUpgrade(store *characters.Store, role characters.Role, tickets *catalog.UpgradeTicketCatalog,
	starter *catalog.Starter, command uint16, plain []byte, cn56, dungeon bool, wallet []gamewire.ItemRecord,
	send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	ctx := context.Background()
	var slot, level uint16
	var template uint32
	var item characters.Item
	var err error
	code := uint16(0x11)
	switch {
	case dungeon:
		code = 0x5f
		err = fmt.Errorf("请返回城镇后使用物品栏扩展券")
	case command == 422:
		slot, err = gamewire.DecodeInventoryUpgrade(plain, cn56)
	case command == 44 && len(plain) == 16 && plain[2] == 0 && plain[15] == 0 && binary.LittleEndian.Uint32(plain[7:]) != 0:
		slot = binary.LittleEndian.Uint16(plain)
		template = binary.LittleEndian.Uint32(plain[7:])
	default:
		err = fmt.Errorf("物品栏扩展请求格式错误")
	}
	if err == nil {
		prof, _ := starter.Profession(role.Profession)
		item, level, err = store.UseInventoryTicket(ctx, role, slot, template, tickets, prof.Job)
	}
	if err != nil {
		if errors.Is(err, characters.ErrInventoryExpansion) {
			code = 0x13
		}
		event(map[string]any{"kind": "inventory_expansion_rejected", "role": role.ID, "command": command, "slot": slot, "template": item.Template, "error": err.Error()})
		switch {
		case command == 44:
			if send(1, 44, characters.Refusal()) != nil {
				return false
			}
		case cn56:
			if send(1, 422, gamewire.InventoryUpgradeResult(code)) != nil {
				return false
			}
		default:
			if send(0, 297, []byte{0, 1, 0, 0}) != nil {
				return false
			}
		}
		notice, e := gamewire.SystemNotice(uint16(role.ID), err.Error())
		return e == nil && send(0, 12, notice) == nil
	}
	if command == 44 {
		if send(1, 44, append([]byte{1}, plain[:11]...)) != nil {
			return false
		}
	} else if cn56 && send(1, 422, gamewire.InventoryUpgradeResult(0)) != nil {
		return false
	}
	if cn56 && send(0, 66, gamewire.InventoryExpansionNotice(level)) != nil {
		return false
	}
	row := gamewire.EmptyItemRecord(item.Slot)
	if item.Quantity != 0 {
		row = gamewire.StoredItemRecord(item)
	}
	if send(0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)) != nil {
		return false
	}
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return false
	}
	gold, err := store.Gold(ctx, role.ID)
	if err != nil {
		return false
	}
	snapshot := gamewire.MainInventorySnapshotWithCurrency(items, gold, wallet)
	binary.LittleEndian.PutUint16(snapshot[1:3], level<<3)
	if send(0, 13, snapshot) != nil {
		return false
	}
	if !cn56 && command == 422 && send(0, 297, []byte{byte(level)}) != nil {
		return false
	}
	event(map[string]any{"kind": "inventory_expanded", "role": role.ID, "command": command, "slot": slot, "template": item.Template, "level": level})
	return true
}
