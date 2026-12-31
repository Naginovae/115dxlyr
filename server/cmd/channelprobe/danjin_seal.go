package main

import (
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"errors"
	"fmt"
)

type danjinSealRequest struct {
	slot, material uint16
	count          uint32
}

// SealingRemovalCn115: C208 contains only two slots, C1122 also identifies
// both templates and the batch count. Bytes after offset 5/15 are padding.
func parseDanjinSeal(id uint16, p []byte) (danjinSealRequest, bool) {
	if len(p) != 16 || p[0] != 0 {
		return danjinSealRequest{}, false
	}
	le := binary.LittleEndian
	req := danjinSealRequest{slot: le.Uint16(p[1:]), count: 1}
	switch id {
	case 208:
		req.material = le.Uint16(p[3:])
	case 1122:
		if le.Uint32(p[3:]) != 490711261 || le.Uint32(p[9:]) != 490711262 {
			return danjinSealRequest{}, false
		}
		req.material = le.Uint16(p[7:])
		req.count = uint32(le.Uint16(p[13:]))
	default:
		return danjinSealRequest{}, false
	}
	return req, req.slot != 0 && req.material != 0 && req.slot != req.material && req.count > 0 && req.count <= 100
}

func (req danjinSealRequest) success(id uint16, reward characters.Item) []byte {
	// One guaranteed jar type. A topped-up stack's result window shows the
	// amount acquired by this request; N14 below carries its current total.
	reward.Quantity = req.count
	row := gamewire.StoredItemRecord(reward)
	le := binary.LittleEndian
	b := []byte{1, 0, 0}
	if id == 1122 {
		b = le.AppendUint16(b, uint16(req.count))
	}
	b = le.AppendUint16(b, req.slot)
	b = le.AppendUint16(b, req.material)
	b = le.AppendUint16(b, 1)
	b = append(b, row[:]...)
	if id == 1122 {
		b = append(b, 0, 0, 0, 0)
	}
	return append(b, make([]byte, (-len(b))&15)...)
}

func handleDanjinSeal(s *characters.Store, r characters.Role, session string, id uint16, p []byte, seq uint16, allowed bool, send func(byte, uint16, []byte) error) error {
	reject := func(message string) error {
		reply := make([]byte, 16)
		reply[1] = 1
		if err := send(1, id, reply); err != nil {
			return err
		}
		b, err := gamewire.SystemNotice(uint16(r.ID), message)
		if err != nil {
			return err
		}
		return send(0, 12, b)
	}
	if !allowed {
		return reject("请在非攻坚频道的城镇或赛丽亚房间使用土罐的笔记本。")
	}
	req, ok := parseDanjinSeal(id, p)
	if !ok {
		return reject("请核对土罐的笔记本、钥匙及使用数量，每次限1至100个。")
	}
	ctx := context.Background()
	key := fmt.Sprintf("%s:%d:%d", session, id, seq)
	reward, _, err := s.UseDanjinSeal(ctx, r.ID, key, req.slot, req.material, req.count)
	if errors.Is(err, characters.ErrInsufficientStack) {
		return reject("所选格中的土罐的笔记本或钥匙不足，每个袖珍罐各需要1个。")
	}
	if err != nil {
		return reject("无法解除封印，请检查笔记本、钥匙所在格和消耗品栏空间。")
	}
	if err = send(1, id, req.success(id, reward)); err != nil {
		return err
	}

	// A jar can take the newly freed notebook slot. Re-read the live rows
	// even on a retry, and publish the final state of each slot only once.
	items, err := s.Items(ctx, r.ID)
	if err != nil {
		return err
	}
	slots := []uint16{req.slot, req.material}
	if reward.Slot != req.slot && reward.Slot != req.material {
		slots = append(slots, reward.Slot)
	}
	rows := make([]gamewire.ItemRecord, 0, len(slots))
	for _, slot := range slots {
		row := gamewire.EmptyItemRecord(slot)
		if it, ok := findSlotItem(items, 0, slot); ok {
			row = gamewire.StoredItemRecord(it)
		}
		rows = append(rows, row)
	}
	return send(0, 14, gamewire.ItemList(0, rows, false))
}
