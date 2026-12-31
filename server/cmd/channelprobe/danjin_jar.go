package main

import (
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

const danjinJarItem = 490711263

type danjinJarRequest struct {
	slot  uint16
	mode  byte
	count uint32
}

// A transport retry must reproduce the previous roll, even when a bonus
// jar now occupies the source slot. Keep this receipt per connection.
type danjinJarSession struct {
	role      int64
	seq       uint16
	request   [8]byte
	reply     []byte
	contracts bool
	roll      func([]catalog.BoosterEntry) (catalog.BoosterEntry, error)
}

// DanjinJarCn115 C2040 has no client-supplied quantity. Mode 0 opens
// one jar, mode 1 opens ten jars from that exact slot.
func parseDanjinJar(p []byte) (danjinJarRequest, bool) {
	if len(p) != 8 || p[1] > 1 || binary.LittleEndian.Uint32(p[4:]) != danjinJarItem {
		return danjinJarRequest{}, false
	}
	req := danjinJarRequest{slot: binary.LittleEndian.Uint16(p[2:]), mode: p[1], count: 1}
	if req.mode == 1 {
		req.count = 10
	}
	first, last, _ := catalog.StackableSlotRange("[new lucky box]")
	return req, req.slot >= 3 && req.slot <= 8 || req.slot >= first && req.slot <= last
}

func openDanjinJar(store *characters.Store, role characters.Role, tickets *catalog.UpgradeTicketCatalog,
	req danjinJarRequest, roll func([]catalog.BoosterEntry) (catalog.BoosterEntry, error)) ([]byte, []characters.BoosterGranted, error) {
	if store == nil || role.ID <= 0 || tickets == nil || !permanentItems || !tickets.Source.PermanentItems {
		return nil, nil, fmt.Errorf("danjin jar unavailable")
	}
	if req.mode > 1 || req.count != 1+9*uint32(req.mode) {
		return nil, nil, fmt.Errorf("invalid danjin jar count")
	}
	jar, ok := tickets.StackableDef(danjinJarItem)
	action := catalog.SectionTokens(jar.Source, "[action type]")
	if !ok || jar.Kind != "[new lucky box]" || int32(role.Level) < jar.MinimumLevel ||
		len(action) != 1 || action[0].Text != "[danjin jar lucky box]" {
		return nil, nil, fmt.Errorf("danjin jar item definition mismatch")
	}
	pools, err := tickets.DanjinJarPools()
	if err != nil {
		return nil, nil, err
	}
	// Validate both pools before any draw. B rewards include more jars,
	// so unlike normal boosters this script allows its own template.
	rewards := make(map[catalog.BoosterEntry]characters.BoosterReward)
	groups := [][]catalog.BoosterEntry{pools.Goods}
	for _, grade := range pools.Grades {
		groups = append(groups, pools.Items[grade.Template])
	}
	for _, entries := range groups {
		for _, entry := range entries {
			switch entry.Template {
			case 30, 31, 43, 44, 2660409, 2660703, 10000388, 10000391:
				// Some CN one-day and three-day contracts are typed
				// [etc]. They must still activate instead of landing in a bag.
				if !store.IsShopContract(entry.Template) {
					return nil, nil, fmt.Errorf("missing danjin contract %d", entry.Template)
				}
			}
			reward, err := storeBoosterReward(tickets, 0, entry)
			if err != nil {
				return nil, nil, err
			}
			rewards[entry] = reward
		}
	}

	// The result always reserves ten 17-byte rows and a four-byte tail,
	// even in single mode. Keep the individual draws, not merged totals.
	reply := make([]byte, 180)
	reply[0], reply[1] = 1, req.mode
	use := characters.BoosterUse{Role: role.ID, Slot: req.slot, Template: danjinJarItem, Count: req.count}
	for i := uint32(0); i < req.count; i++ {
		grade, err := roll(pools.Grades)
		if err != nil {
			return nil, nil, err
		}
		b, err := roll(pools.Items[grade.Template])
		if err != nil {
			return nil, nil, err
		}
		a, err := roll(pools.Goods)
		if err != nil {
			return nil, nil, err
		}
		row := reply[6+i*17:]
		row[0] = byte(grade.Template)
		binary.LittleEndian.PutUint32(row[1:], a.Template)
		binary.LittleEndian.PutUint32(row[5:], b.Template)
		binary.LittleEndian.PutUint32(row[9:], a.Count)
		binary.LittleEndian.PutUint32(row[13:], b.Count)
		use.Rewards = append(use.Rewards, rewards[a], rewards[b])
	}
	_, granted, err := store.UseBooster(context.Background(), use)
	if err != nil {
		return nil, nil, err
	}
	return reply, granted, nil
}

// allowed includes event 2636 and the town-only, non-raid restriction.
func (s *danjinJarSession) handle(store *characters.Store, role characters.Role, p []byte, seq uint16, tickets *catalog.UpgradeTicketCatalog,
	allowed bool, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	reject := func(message string) bool {
		notice, err := gamewire.SystemNotice(uint16(role.ID), message)
		return send(1, 2040, []byte{0, 1, 0, 0}) == nil && err == nil && send(0, 12, notice) == nil
	}
	if !allowed {
		return reject("请在活动开放期间，前往非攻坚频道的城镇或赛丽亚房间开启土罐的袖珍罐。")
	}
	if store == nil || tickets == nil {
		return reject("暂时无法读取土罐的袖珍罐资料，道具未消耗。")
	}
	req, ok := parseDanjinJar(p)
	if !ok {
		return reject("请检查土罐的袖珍罐所在格，每次可开启1个或10个。")
	}
	if s.role == role.ID && s.seq == seq && s.reply != nil {
		if s.request != [8]byte(p) {
			return reject("土罐的袖珍罐开启请求已变化，请重新选择。")
		}
	} else {
		roll := s.roll
		if roll == nil {
			roll = rollBooster
		}
		reply, granted, err := openDanjinJar(store, role, tickets, req, roll)
		if err != nil {
			event(map[string]any{"kind": "danjin_jar_rejected", "role": role.ID, "slot": req.slot, "count": req.count, "error": err.Error()})
			return reject(itemUseRefusal(err, nil))
		}
		s.role, s.seq, s.request, s.reply = role.ID, seq, [8]byte(p), reply
		s.contracts = grantedContract(store, granted)
		event(map[string]any{"kind": "danjin_jar_opened", "role": role.ID, "slot": req.slot, "count": req.count, "grants": granted})
	}
	// Granting a bonus jar may have already replenished the source slot.
	// Send the post-commit snapshot instead of the intermediate stack.
	ctx := context.Background()
	items, itemErr := store.Items(ctx, role.ID)
	gold, goldErr := store.Gold(ctx, role.ID)
	if itemErr != nil || goldErr != nil || send(1, 2040, s.reply) != nil ||
		send(0, 13, gamewire.MainInventorySnapshot(items, gold)) != nil {
		return false
	}
	return !s.contracts || sendShopContracts(store, role.ID, send) == nil
}
