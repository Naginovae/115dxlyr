package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"time"
)

func guildCargoBody(b []byte, n int) bool {
	if len(b) < n || len(b) > n+3 {
		return false
	}
	for _, v := range b[n:] {
		if v != 0 {
			return false
		}
	}
	return true
}
func handleGuildCargo(ctx context.Context, store *characters.Store, role characters.Role, r *catalog.GuildProgressRules, resolve func(uint32) (catalog.Item, bool), op uint16, b []byte, key string, now time.Time, send func(byte, uint16, []byte) error) (bool, error) {
	fail := func() (bool, error) { return true, send(1, op, gamewire.GuildActionErrorCN(0x24)) }
	const account = "local-stage1"
	action := func(kind int, item catalog.Item, from, to uint16, toTemplate, count uint32) (characters.GuildCargoResult, error) {
		if !item.Stackable {
			return store.GuildCargoEquipmentAction(ctx, account, role.ID, r, kind, item, from, to, toTemplate, count, key, now)
		}
		return store.GuildCargoStackAction(ctx, account, role.ID, r, kind, item, from, to, toTemplate, count, key, now)
	}
	snapshot := func() error {
		cap, rows, e := store.GuildCargoStacks(ctx, account, role.ID)
		if e != nil {
			return e
		}
		out, e := gamewire.GuildCargo261CN(cap, rows)
		if e != nil {
			return e
		}
		return send(1, 261, out)
	}
	refresh := func() error {
		bag, e := mailInventory(ctx, store, role.ID)
		if e != nil {
			return e
		}
		return send(bag.Kind, bag.ID, bag.Body)
	}
	switch op {
	case 261:
		if !guildCargoBody(b, 0) {
			return fail()
		}
		if e := snapshot(); e != nil {
			return fail()
		}
		return true, nil
	case 262:
		if !guildCargoBody(b, 0) {
			return fail()
		}
		rows, e := store.GuildCargoHistory(ctx, account, role.ID)
		if e != nil {
			return fail()
		}
		out, e := gamewire.GuildCargo262CN(rows)
		if e != nil {
			return fail()
		}
		return true, send(1, op, out)
	case 265:
		if !guildCargoBody(b, 0) {
			return fail()
		}
		if _, _, e := store.GuildCargoStacks(ctx, account, role.ID); e != nil {
			return fail()
		}
		if _, e := store.UpgradeGuildCargo(ctx, account, role.ID, r, key, now); e != nil {
			return fail()
		}
		if e := send(1, op, []byte{1}); e != nil {
			return true, e
		}
		if e := snapshot(); e != nil {
			return true, e
		}
		return true, refresh()
	case 247:
		if !guildCargoBody(b, 13) || b[0] != 0 {
			return fail()
		}
		from := binary.LittleEndian.Uint16(b[1:])
		id := binary.LittleEndian.Uint32(b[3:])
		count := binary.LittleEndian.Uint32(b[7:])
		to := binary.LittleEndian.Uint16(b[11:])
		item, ok := resolve(id)
		if !ok {
			return fail()
		}
		v, e := action(1, item, from, to, 0, count)
		if e != nil {
			return fail()
		}
		out := make([]byte, 10)
		out[0] = 1
		binary.LittleEndian.PutUint16(out[2:], from)
		binary.LittleEndian.PutUint32(out[4:], v.Count)
		binary.LittleEndian.PutUint16(out[8:], to)
		if e = send(1, op, out); e != nil {
			return true, e
		}
		if !item.Stackable {
			return true, refresh()
		}
		return true, nil
	case 248:
		if !guildCargoBody(b, 11) || b[10] != 0 {
			return fail()
		}
		from := binary.LittleEndian.Uint16(b)
		id := binary.LittleEndian.Uint32(b[2:])
		count := binary.LittleEndian.Uint32(b[6:])
		item, ok := resolve(id)
		if !ok {
			return fail()
		}
		v, e := action(2, item, from, 0, 0, count)
		if e != nil {
			return fail()
		}
		out := make([]byte, 10)
		out[0] = 1
		binary.LittleEndian.PutUint16(out[1:], from)
		binary.LittleEndian.PutUint16(out[4:], v.Dest)
		binary.LittleEndian.PutUint32(out[6:], v.Count)
		if e = send(1, op, out); e != nil {
			return true, e
		}
		if !item.Stackable {
			return true, refresh()
		}
		return true, nil
	case 249:
		if !guildCargoBody(b, 12) {
			return fail()
		}
		from := binary.LittleEndian.Uint16(b)
		id := binary.LittleEndian.Uint32(b[2:])
		to := binary.LittleEndian.Uint16(b[6:])
		dest := binary.LittleEndian.Uint32(b[8:])
		item, ok := resolve(id)
		if !ok {
			return fail()
		}
		if _, e := action(3, item, from, to, dest, 0); e != nil {
			return fail()
		}
		out := binary.LittleEndian.AppendUint16([]byte{1}, from)
		out = binary.LittleEndian.AppendUint16(out, to)
		return true, send(1, op, out)
	}
	return false, nil
}
