package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"errors"
	"time"
)

func handleGuildProgress(ctx context.Context, store *characters.Store, role characters.Role, r *catalog.GuildProgressRules, op uint16, b []byte, key string, server byte, now time.Time, send func(byte, uint16, []byte) error, refreshStats func() error) (bool, error) {
	if op == 753 {
		if len(b) < 4 || len(b) > 7 {
			return true, send(1, op, gamewire.GuildActionErrorCN(36))
		}
		for _, v := range b[4:] {
			if v != 0 {
				return true, send(1, op, gamewire.GuildActionErrorCN(36))
			}
		}
		content := binary.LittleEndian.Uint32(b)
		result, e := store.BuyGuildContent(ctx, "local-stage1", role.ID, r, int(content), key, now, refreshStats != nil)
		if e != nil {
			code := uint16(36)
			if errors.Is(e, characters.ErrGuildFunds) {
				code = 22
			}
			return true, send(1, op, gamewire.GuildActionErrorCN(code))
		}
		out := make([]byte, 6)
		out[0] = 1
		binary.LittleEndian.PutUint32(out[2:], content)
		if e = send(1, op, out); e != nil {
			return true, e
		}
		if result.BagChanged {
			bag, e := mailInventory(ctx, store, role.ID)
			if e != nil {
				return true, e
			}
			if e = send(bag.Kind, bag.ID, bag.Body); e != nil {
				return true, e
			}
		}
		_, head, hall, e := guildReadProfilePackets(ctx, store, role, server, r.GuildRules, now)
		if e != nil {
			return true, e
		}
		if e = guildSendPreview(append(head, hall...), send); e != nil {
			return true, e
		}
		if kind := r.Contents[int(content)].Kind; (kind == 3 || kind == 5) && refreshStats != nil {
			return true, refreshStats()
		}
		return true, nil
	}
	if op == 1762 {
		return true, send(1, op, []byte{1})
	}
	if op != 1763 {
		return false, nil
	}
	// The 567 client pads guild hall actions to 64 bytes. Check the
	// padding before passing the semantic request to the existing handlers.
	if len(b) == 64 {
		size := 13
		if binary.LittleEndian.Uint32(b[1:]) == 6 {
			size = 57
		}
		for _, value := range b[size:] {
			if value != 0 {
				return true, send(1, op, gamewire.GuildActionErrorCN(36))
			}
		}
		b = b[:size]
	}
	if len(b) >= 9 && binary.LittleEndian.Uint32(b[1:]) == 6 {
		npc := binary.LittleEndian.Uint32(b[5:])
		if npc != 0 && npc != 400001064 {
			return true, send(1, op, gamewire.GuildActionErrorCN(36))
		}
		n := (len(b) - 9) / 4
		if n > 12 {
			return true, send(1, op, gamewire.GuildActionErrorCN(36))
		}
		for _, v := range b[9+n*4:] {
			if v != 0 {
				return true, send(1, op, gamewire.GuildActionErrorCN(36))
			}
		}
		var ids []uint32
		for j := 0; j < n; j++ {
			id := binary.LittleEndian.Uint32(b[9+j*4:])
			if id != 0 {
				ids = append(ids, id)
			}
		}
		return handleGuildTrainer567(ctx, store, role, r, 6, ids, key, server, now, send)
	}
	if len(b) < 13 || len(b) > 16 {
		return false, nil
	}
	for _, v := range b[13:] {
		if v != 0 {
			return false, nil
		}
	}
	req := binary.LittleEndian.Uint32(b[1:])
	npc := binary.LittleEndian.Uint32(b[5:])
	val := binary.LittleEndian.Uint32(b[9:])
	if req == 3 && (npc == 400001064 || npc == 0) && val >= 5001 && val <= 5016 {
		return handleGuildTrainer567(ctx, store, role, r, 3, []uint32{val}, key, server, now, send)
	}
	if req == 3 || req == 4 {
		g, e := store.CraftGuildBenefit(ctx, "local-stage1", role.ID, r, npc, val, key, now)
		code := uint32(0)
		if e != nil {
			code = 21
			if req == 4 {
				code = 14
				if errors.Is(e, characters.ErrGuildFunds) {
					code = 17
				} else if errors.Is(e, characters.ErrGuildNPCBusy) {
					code = 23
				}
			} else if errors.Is(e, characters.ErrGuildFunds) {
				code = 10
			}
		}
		out := make([]byte, 9)
		out[0] = 1
		binary.LittleEndian.PutUint32(out[1:], req)
		binary.LittleEndian.PutUint32(out[5:], code)
		if err := send(1, op, out); err != nil {
			return true, err
		}
		if e != nil {
			return true, nil
		}
		if g.BagChanged {
			bag, e := mailInventory(ctx, store, role.ID)
			if e != nil {
				return true, e
			}
			if e = send(bag.Kind, bag.ID, bag.Body); e != nil {
				return true, e
			}
		}
		_, head, hall, e := guildReadProfilePackets(ctx, store, role, server, r.GuildRules, now)
		if e != nil {
			return true, e
		}
		return true, guildSendPreview(append(head, hall...), send)
	}
	if req != 1 && req != 2 {
		return false, nil
	}
	var days int
	if req == 2 {
		days = int(val)
	}
	n, e := store.GuildNPCAction(ctx, "local-stage1", role.ID, r, npc, int(req), days, key, now)
	code := uint32(0)
	if e != nil {
		code = 14
		if req == 2 {
			code = 95
		} else if errors.Is(e, characters.ErrGuildNPCBusy) {
			code = 18
		} else if npc == 400001060 && errors.Is(e, characters.ErrGuildNPCCondition) {
			code = 22
		}
	}
	out := make([]byte, 9)
	out[0] = 1
	binary.LittleEndian.PutUint32(out[1:], req)
	binary.LittleEndian.PutUint32(out[5:], code)
	if err := send(1, op, out); err != nil {
		return true, err
	}
	if e != nil {
		return true, nil
	}
	delta := make([]byte, 16)
	binary.LittleEndian.PutUint32(delta, n.ID)
	binary.LittleEndian.PutUint32(delta[4:], uint32(n.Level))
	binary.LittleEndian.PutUint32(delta[8:], uint32(n.Finish))
	binary.LittleEndian.PutUint32(delta[12:], uint32(n.Contract))
	if e = send(0, 1810, delta); e != nil {
		return true, e
	}
	_, head, hall, e := guildReadProfilePackets(ctx, store, role, server, r.GuildRules, now)
	if e != nil {
		return true, e
	}
	return true, guildSendPreview(append(head, hall...), send)
}

func handleGuildTrainer567(ctx context.Context, store *characters.Store, role characters.Role, r *catalog.GuildProgressRules, req uint32, ids []uint32, key string, server byte, now time.Time, send func(byte, uint16, []byte) error) (bool, error) {
	g, e := store.GuildTrainerAction567(ctx, "local-stage1", role.ID, r, req == 3, ids, key, now)
	code := uint32(0)
	if e != nil {
		code = 1
		if req == 3 {
			code = 17
			if errors.Is(e, characters.ErrGuildFunds) {
				code = 10
			} else if errors.Is(e, characters.ErrGuildNPCCondition) || errors.Is(e, characters.ErrGuildTrainerPrerequisite) {
				code = 21
			}
		}
	}
	response := make([]byte, 9)
	response[0] = 1
	binary.LittleEndian.PutUint32(response[1:], req)
	binary.LittleEndian.PutUint32(response[5:], code)
	if err := send(1, 1763, response); err != nil {
		return true, err
	}
	if e != nil {
		if errors.Is(e, characters.ErrGuildTrainerPrerequisite) {
			notice, err := gamewire.SystemNotice(uint16(role.ID), "请先依次解锁本类别的低等级增益。")
			if err != nil {
				return true, err
			}
			return true, send(0, 12, notice)
		}
		return true, nil
	}
	// Native action 3 and action 6 refresh the trainer's own data only.
	// A guild identity/profile or all-hall snapshot may rebuild the active
	// dialog. The prior C# reference sends S1763, N1814, then inventory/gold
	// only when a purchase actually changed the bag.
	h, e := store.GuildHallDisplay(ctx, "local-stage1", role.ID, now)
	if e != nil {
		return true, e
	}
	if e = send(0, 1814, append([]byte(nil), h.Trainer[:]...)); e != nil {
		return true, e
	}
	// The native success ACK has no visible action-6 text in this client.
	// Report the committed result in normal system chat, not a modal
	// window or a profile rebuild. Packet replay remains silent.
	if req == 6 && !g.Replayed {
		message := "训练教官增益设置已保存。"
		if !g.Applied {
			message = "训练教官增益设置已是当前选择，无需重复修改。"
		}
		notice, err := gamewire.SystemNotice(uint16(role.ID), message)
		if err != nil {
			return true, err
		}
		if err = send(0, 12, notice); err != nil {
			return true, err
		}
	}
	if g.BagChanged {
		bag, e := mailInventory(ctx, store, role.ID)
		if e != nil {
			return true, e
		}
		if e = send(bag.Kind, bag.ID, bag.Body); e != nil {
			return true, e
		}
	}
	return true, nil
}
