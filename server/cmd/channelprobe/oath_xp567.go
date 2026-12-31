package main

import (
	"context"
	"encoding/binary"
	"errors"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func withStoredOath567(store *characters.Store, payload []byte, season catalog.OathSeason567) ([]byte, error) {
	state, err := store.OathProgress567(context.Background(), time.Now())
	if err != nil {
		return nil, err
	}
	return gamewire.WithOathXP567(payload, season, state.XP)
}

func storedOathEntry567(store *characters.Store, season catalog.OathSeason567, level byte) ([]gamewire.RaidPacket, error) {
	if season.InitialLevel(level) == 0 {
		return nil, nil
	}
	state, err := store.OathProgress567(context.Background(), time.Now())
	if err != nil {
		return nil, err
	}
	return gamewire.OathProgressEntry567(season, level, state), nil
}

func useOathXP507(store *characters.Store, role characters.Role, season catalog.OathSeason567, tickets *catalog.UpgradeTicketCatalog, p []byte, inTown bool) ([]gamewire.RaidPacket, error) {
	if !inTown {
		return nil, errors.New("请在赛丽亚房间或城镇使用迷雾誓约经验道具。")
	}
	if store == nil || tickets == nil || !tickets.Source.PermanentItems || role.ID <= 0 || season.InitialLevel(role.Level) == 0 || len(p) != 80 || binary.LittleEndian.Uint32(p[7:]) != 395 {
		return nil, errors.New("请在115级后使用有效的迷雾誓约经验道具。")
	}
	// One untargeted use. Resolve both the item and its gain from the server.
	for i, b := range p {
		if i < 2 || (i >= 7 && i < 11) {
			continue
		}
		if i == 63 && b != 1 || i != 63 && b != 0 {
			return nil, errors.New("迷雾誓约经验道具每次只能使用1个。")
		}
	}
	slot := binary.LittleEndian.Uint16(p)
	ctx := context.Background()
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return nil, err
	}
	index := -1
	for i, it := range items {
		if it.Space == 0 && it.Slot == slot {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, errors.New("未找到迷雾誓约经验道具。")
	}
	item, ok := tickets.StackableDef(items[index].Template)
	if !ok {
		return nil, errors.New("缺少迷雾誓约经验道具配置。")
	}
	gold, err := store.Gold(ctx, role.ID)
	if err != nil {
		return nil, err
	}
	state, left, err := store.UseOathXP567(ctx, role.ID, slot, item, season, time.Now())
	if err != nil {
		return nil, err
	}
	if left.Quantity == 0 {
		items = append(items[:index], items[index+1:]...)
	} else {
		items[index].Quantity = left.Quantity
	}
	reply := make([]byte, 16)
	reply[0], reply[8] = 1, 1
	copy(reply[1:4], p[:3])
	copy(reply[4:8], p[7:11])
	out := []gamewire.RaidPacket{{Kind: 1, ID: 507, Body: reply}, {Kind: 0, ID: 13, Body: gamewire.MainInventorySnapshot(items, gold)}}
	return append(out, gamewire.OathProgressEntry567(season, role.Level, state)...), nil
}
