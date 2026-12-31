package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

var (
	errPackage510Town      = errors.New("请回到城镇再开启商城礼包。")
	errPackage510Slot      = errors.New("请选择背包消耗品栏中的商城礼包。")
	errPackage510Item      = errors.New("该格没有可开启的固定商城礼包，请检查背包。")
	errPackage510Duplicate = errors.New("该格的礼包刚刚已开启，请查看背包。")
)

type package510Key struct {
	role int64
	slot uint16
}

// The observed request only identifies a slot, with no purchase ID or
// request nonce. Suppress rapid repeats across connections for the same
// role and slot. Failures leave no marker, so a corrected request can retry.
type package510Gate struct {
	mu     sync.Mutex
	recent map[package510Key]time.Time
}

type package510Result struct {
	slot     uint16
	template uint32
	grants   []characters.BoosterGranted
	avatar   bool
}

func (gate *package510Gate) use(store *characters.Store, role int64, plain []byte, inTown bool,
	lookup func(uint32) (catalog.Item, bool),
	open func(uint16, uint32) (characters.Item, []characters.BoosterGranted, error),
	avatars ...avatarPackageSource,
) (package510Result, error) {
	var result package510Result
	if !inTown || role <= 0 || role >= 65535 {
		return result, errPackage510Town
	}
	choices, err := package510Choices(plain)
	if err != nil {
		return result, err
	}
	result.slot = binary.LittleEndian.Uint16(plain)
	first, last, valid := characters.StackableSlotRange(usableCeraPackage)
	if !valid || result.slot < first || result.slot > last {
		return result, errPackage510Slot
	}
	gate.mu.Lock()
	defer gate.mu.Unlock()
	key := package510Key{role, result.slot}
	now := time.Now()
	for k, until := range gate.recent {
		if !now.Before(until) {
			delete(gate.recent, k)
		}
	}
	if _, ok := gate.recent[key]; ok {
		return result, errPackage510Duplicate
	}

	items, err := store.Items(context.Background(), role)
	if err != nil {
		return result, err
	}
	item, ok := findSlotItem(items, 0, result.slot)
	if !ok || item.Quantity == 0 || item.ID != 0 {
		return result, errPackage510Item
	}
	result.template = item.Template
	def, ok := lookup(item.Template)
	if !ok || def.ID != item.Template || !def.Stackable {
		return result, errPackage510Item
	}
	switch {
	case store.DevilItem(item.Template) && len(choices) == 0:
		_, err = store.UseDevilItem(context.Background(), role, result.slot, item.Template)
	case def.Kind == usableCeraPackage:
		// 56.5: 42 00 00 00 00 00 00 00 for the forest box in slot 66.
		if len(choices) != 0 {
			return result, errPackage510Slot
		}
		_, result.grants, err = open(result.slot, result.template)
	case def.Kind == avatarCeraPackage:
		if !permanentItems || len(avatars) != 1 || avatars[0].role.ID != role {
			return result, errPackage510Item
		}
		result.avatar = true
		result.grants, err = avatars[0].open(store, result.slot, result.template, choices)
	default:
		return result, errPackage510Item
	}
	if err != nil {
		return result, err
	}
	if gate.recent == nil {
		gate.recent = make(map[package510Key]time.Time)
	}
	gate.recent[key] = time.Now().Add(2 * time.Second)
	return result, nil
}

// The avatar option dialog shares the CN115 CMD160 result handler with
// other boxes. Keep the existing notification sequence for plain packages.
func (r package510Result) notifications(store *characters.Store, role int64, useErr error) ([]entryPacket, error) {
	var packets []entryPacket
	if r.avatar {
		reply := characters.Refusal()
		if useErr == nil {
			reply = gamewire.UsedBooster(r.slot, r.template, r.grants)
		}
		packets = append(packets, entryPacket{"package_avatar_result", 1, 160, reply})
	}
	if useErr == nil || useErr == errPackage510Duplicate {
		items, err := store.Items(context.Background(), role)
		if err != nil {
			return nil, err
		}
		gold, err := store.Gold(context.Background(), role)
		if err != nil {
			return nil, err
		}
		// The first reward can immediately reuse a consumed package's slot.
		row := gamewire.EmptyItemRecord(r.slot)
		if actual, found := findSlotItem(items, 0, r.slot); found {
			row = gamewire.StoredItemRecord(actual)
		}
		packets = append(packets,
			entryPacket{"package_slot", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)},
			entryPacket{"package_inventory", 0, 13, gamewire.MainInventorySnapshot(items, gold)})
		if r.avatar {
			packets = append(packets, entryPacket{"package_avatars", 0, 13, gamewire.AvatarInventoryList(0, spaceRowsFor(items, 1))})
		}
	}
	var message string
	switch useErr {
	case nil:
		message = fmt.Sprintf("商城礼包已开启，%d 项奖励已放入背包。", len(r.grants))
	case errPackage510Town, errPackage510Slot, errPackage510Item, errPackage510Duplicate, errAvatarPackageJob, errAvatarPackageOption:
		message = useErr.Error()
	default:
		message = itemUseRefusal(useErr, nil)
	}
	body, err := gamewire.SystemNotice(uint16(role), message)
	if err != nil {
		return nil, err
	}
	return append(packets, entryPacket{"package_notice", 0, 12, body}), nil
}
