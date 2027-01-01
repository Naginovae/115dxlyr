package main

import (
	"bytes"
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

// A channel processes requests serially. Remember successful commits before
// emitting packets, even when the stack vanished. Bound the replay window so
// a long-lived channel's 16-bit sequence cannot permanently block future use.
type oathXPReplayKey567 struct {
	role     int64
	sequence uint16
}
type oathXPReplayReceipt567 struct {
	request []byte
	at      time.Time
}
type oathXPReplay567 struct {
	receipts map[oathXPReplayKey567]oathXPReplayReceipt567
}

func (r *oathXPReplay567) handle(store *characters.Store, role characters.Role, season catalog.OathSeason567, tickets *catalog.UpgradeTicketCatalog, p []byte, inTown bool, sequence uint16) ([]gamewire.RaidPacket, error) {
	now := time.Now()
	key := oathXPReplayKey567{role.ID, sequence}
	for k, v := range r.receipts {
		if now.Sub(v.at) > time.Minute {
			delete(r.receipts, k)
		}
	}
	if receipt, ok := r.receipts[key]; ok {
		if !bytes.Equal(receipt.request, p) {
			return nil, errors.New("重复序号的经验道具请求不一致。")
		}
		if !inTown {
			return nil, errors.New("只能在城镇使用誓约经验道具。")
		}
		state, err := store.OathProgress567(context.Background(), now)
		if err != nil {
			return nil, err
		}
		return oathXPResponse567(store, role, season, p, state)
	}
	return useOathXP507(store, role, season, tickets, p, inTown, func() {
		if r.receipts == nil {
			r.receipts = make(map[oathXPReplayKey567]oathXPReplayReceipt567)
		}
		if len(r.receipts) >= 128 {
			var oldestKey oathXPReplayKey567
			var oldest time.Time
			for k, v := range r.receipts {
				if oldest.IsZero() || v.at.Before(oldest) {
					oldest = v.at
					oldestKey = k
				}
			}
			delete(r.receipts, oldestKey)
		}
		r.receipts[key] = oathXPReplayReceipt567{append([]byte(nil), p...), now}
	})
}

func useOathXP507(store *characters.Store, role characters.Role, season catalog.OathSeason567, tickets *catalog.UpgradeTicketCatalog, p []byte, inTown bool, committed ...func()) ([]gamewire.RaidPacket, error) {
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
	item := catalog.Item{ID: items[index].Template, Stackable: true, Kind: "[etc]"}
	if season.ExperienceRule(item.ID, role.Level).XP == 0 {
		return nil, errors.New("该道具不支持誓约经验增加。")
	}
	state, _, err := store.UseOathXP567(ctx, role.ID, slot, item, season, time.Now())
	if err != nil {
		return nil, err
	}
	for _, callback := range committed {
		callback()
	}
	return oathXPResponse567(store, role, season, p, state)
}

func oathXPResponse567(store *characters.Store, role characters.Role, season catalog.OathSeason567, p []byte, state characters.OathProgress567) ([]gamewire.RaidPacket, error) {
	additionalAccountFame567.setXP(state.XP)
	ctx := context.Background()
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return nil, err
	}
	gold, err := store.Gold(ctx, role.ID)
	if err != nil {
		return nil, err
	}
	reply := make([]byte, 16)
	reply[0], reply[8] = 1, 1
	copy(reply[1:4], p[:3])
	copy(reply[4:8], p[7:11])
	out := []gamewire.RaidPacket{{Kind: 1, ID: 507, Body: reply}, {Kind: 0, ID: 13, Body: gamewire.MainInventorySnapshot(items, gold)}}
	return append(out, gamewire.OathProgressEntry567(season, role.Level, state)...), nil
}

// Ordinary group modes are the season slots used by the old server. Modes
// without an established season slot are deliberately left to their PVF audit.
func oathRaidDifficulty567(mode string) (byte, bool) {
	switch mode {
	case "normal", "solo":
		return 0, true
	case "expert", "hard":
		return 1, true
	case "single", "master":
		return 2, true
	case "king", "match":
		return 3, true
	case "heroes":
		return 4, true
	default:
		return 0, false
	}
}
