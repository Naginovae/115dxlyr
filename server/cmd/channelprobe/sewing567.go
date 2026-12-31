package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// The 56.7 seasonal script uses two draws, first the rarity and then a
// weighted row from that rarity. The last two groups award outfits directly.
func (m *seasonShop567) drawSewing567() (characters.BoosterReward, error) {
	var empty characters.BoosterReward
	if m == nil || m.material != characters.SewingThread567 || m.cost != 2 || len(m.rates) != 5 || len(m.pools) != 5 {
		return empty, fmt.Errorf("incomplete sewing catalog")
	}
	group, err := rollBooster(m.rates)
	if err != nil || group.Template >= 5 {
		return empty, fmt.Errorf("invalid sewing group")
	}
	choice, err := rollBooster(m.pools[group.Template])
	if err != nil {
		return empty, err
	}
	if group.Template >= 3 {
		return characters.BoosterReward{Template: choice.Template, Count: choice.Count, Avatar: true}, nil
	}
	return m.reward(choice)
}

// C208 is shared with the Danjin notebook. Only C1122 identifies the
// templates on the wire, so C208 needs ownership checks in the transaction.
func (m *seasonShop567) handleSewing567(store *characters.Store, role characters.Role, session string, op uint16, body []byte, seq uint16, allowed bool, send func(byte, uint16, []byte) error) (bool, error) {
	if m == nil || store == nil || role.ID <= 0 || len(body) != 16 || op != 208 && op != 1122 {
		return false, nil
	}
	le := binary.LittleEndian
	slot, thread, count := le.Uint16(body[1:]), le.Uint16(body[3:]), uint32(1)
	reject := func(text string) (bool, error) {
		failure := make([]byte, 16)
		failure[1] = 1
		if err := send(1, op, failure); err != nil {
			return true, err
		}
		msg, err := gamewire.SystemNotice(uint16(role.ID), text)
		if err != nil {
			return true, err
		}
		return true, send(0, 12, msg)
	}
	if op == 1122 {
		machine, material := le.Uint32(body[3:]), le.Uint32(body[9:])
		if machine != seasonGrouped567 && material != characters.SewingThread567 {
			return false, nil
		}
		thread, count = le.Uint16(body[7:]), uint32(le.Uint16(body[13:]))
		if machine != seasonGrouped567 || material != characters.SewingThread567 || count < 1 || count > 100 {
			return reject("请核对奇迹缝纫机和线团，每次可使用 1 至 100 台。")
		}
	}
	enabled := allowed && body[0] == 0 && session != "" && int32(role.Level) >= m.items[seasonGrouped567].MinimumLevel
	var draw func() (characters.BoosterReward, error)
	if enabled {
		draw = m.drawSewing567
	}
	ctx := context.Background()
	key := fmt.Sprintf("%s:%d:%d", session, op, seq)
	results, err := store.UseSewing567(ctx, role.ID, key, slot, thread, count, draw)
	if errors.Is(err, characters.ErrNotSewing567) && op == 208 {
		return false, nil
	}
	if !allowed {
		return reject("请在普通频道城镇使用奇迹缝纫机。")
	}
	if errors.Is(err, characters.ErrInsufficientStack) {
		return reject(fmt.Sprintf("所选格数量不足，本次需要奇迹缝纫机 %d 台、线团 %d 个。", count, count*m.cost))
	}
	if err != nil || !enabled {
		return reject("无法使用奇迹缝纫机，请检查缝纫机、线团所在格和消耗品栏、装扮栏的剩余空间。")
	}
	// C1122 reports one core per affected reward stack. Merge the deltas
	// of identical selector rolls, but keep separate avatar instances.
	if op == 1122 {
		bySlot := map[uint16]int{}
		aggregated := results[:0]
		for _, it := range results {
			if it.Space == 0 {
				if idx, exists := bySlot[it.Slot]; exists {
					aggregated[idx].Quantity += it.Quantity
					continue
				}
				bySlot[it.Slot] = len(aggregated)
			}
			aggregated = append(aggregated, it)
		}
		results = aggregated
	}
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return true, err
	}
	// SealingRemovalCn115.Success: an optional batch count, two source
	// slots, a count of 212-byte item cores, and a 4-byte batch trailer.
	reply := []byte{1, 0, 0}
	if op == 1122 {
		reply = le.AppendUint16(reply, uint16(count))
	}
	reply = le.AppendUint16(reply, slot)
	reply = le.AppendUint16(reply, thread)
	reply = le.AppendUint16(reply, uint16(len(results)))
	slots := []uint16{slot, thread}
	avatar := false
	for _, result := range results {
		row := gamewire.StoredItemRecord(result)
		reply = append(reply, row[:]...)
		if result.Space == 1 {
			avatar = true
		} else {
			slots = append(slots, result.Slot)
		}
	}
	if op == 1122 {
		reply = append(reply, 0, 0, 0, 0)
	}
	reply = append(reply, make([]byte, (-len(reply))&15)...)
	if err = send(1, op, reply); err != nil {
		return true, err
	}
	// Refresh only the final contents. A selector can reuse the source
	// slot or merge with another result from this batch.
	seen := map[uint16]bool{}
	rows := make([]gamewire.ItemRecord, 0, len(slots))
	for _, n := range slots {
		if seen[n] {
			continue
		}
		seen[n] = true
		rec := gamewire.EmptyItemRecord(n)
		if it, found := findSlotItem(items, 0, n); found {
			rec = gamewire.StoredItemRecord(it)
		}
		rows = append(rows, rec)
	}
	if err = send(0, 14, gamewire.ItemList(0, rows, false)); err != nil {
		return true, err
	}
	if avatar {
		return true, send(0, 13, gamewire.AvatarInventoryList(0, spaceRowsFor(items, 1)))
	}
	return true, nil
}
