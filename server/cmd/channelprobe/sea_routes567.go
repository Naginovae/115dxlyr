package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"sort"
)

func seaGate567(r catalog.SeaRoutes567, town *world.Session) bool {
	return town != nil && !town.Transient && town.Role.Mode != characters.CharacterModeOdyssey && town.Role.Level >= 115 && r.Gates[[2]uint32{town.Position.Town, town.Position.Area}]
}

func seaPermissions567(r catalog.SeaRoutes567) ([]byte, error) {
	ids := make([]uint32, 0, len(r.Fame))
	for id := range r.Fame {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) != 4 {
		return nil, fmt.Errorf("incomplete sea routes")
	}
	p := binary.LittleEndian.AppendUint16(nil, uint16(len(ids)))
	for _, id := range ids {
		v := r.Fame[id]
		if !catalog.SeaDungeon567(id) || len(v) == 0 || len(v) > 5 {
			return nil, fmt.Errorf("invalid sea fame")
		}
		p = binary.LittleEndian.AppendUint32(p, id)
		p = append(p, byte(len(v)-1))
	}
	return p, nil
}

func chooseSeaRoute567(r catalog.SeaRoutes567, town *world.Session, level byte, fame uint32, body []byte, roll uint64) (catalog.Dungeon, error) {
	if !seaGate567(r, town) || level < 115 || len(body) != 32 || binary.LittleEndian.Uint32(body[16:]) != 0 {
		return catalog.Dungeon{}, entryDenied("未满足千海天地下城入口条件。")
	}
	for i, v := range body[5:] {
		at := i + 5
		if at == 9 || at == 10 {
			if v != 255 {
				return catalog.Dungeon{}, fmt.Errorf("sea selection requires solo")
			}
			continue
		}
		if v != 0 {
			return catalog.Dungeon{}, fmt.Errorf("invalid sea mode or reserved option")
		}
	}
	id := binary.LittleEndian.Uint32(body)
	tier := int(body[4])
	v := r.Fame[id]
	if tier >= len(v) || !catalog.SeaDungeon567(id) {
		return catalog.Dungeon{}, entryDenied("当前地下城难度不可用。")
	}
	if fame < v[tier] {
		return catalog.Dungeon{}, entryDenied(fmt.Sprintf("冒险家名望不足，要求%d，当前%d。", v[tier], fame))
	}
	var total uint64
	var chosen catalog.Dungeon
	for _, d := range r.Dungeons.Dungeons {
		if d.ID != id {
			continue
		}
		if !d.SeaRoute567() || d.MazeWeight == 0 || len(d.Rooms) == 0 {
			return catalog.Dungeon{}, fmt.Errorf("invalid sea route")
		}
		total += uint64(d.MazeWeight)
		if chosen.ID == 0 && roll < total {
			chosen = d
		}
	}
	if chosen.ID == 0 || roll >= total {
		return catalog.Dungeon{}, fmt.Errorf("sea route missing")
	}
	chosen.Difficulty = byte(tier)
	chosen.MinimumFame = v[tier]
	return chosen, nil
}

func selectSeaRoute567(store *characters.Store, role int64, r catalog.SeaRoutes567, body []byte, town *world.Session, level byte) (catalog.Dungeon, error) {
	if len(body) != 32 {
		return catalog.Dungeon{}, fmt.Errorf("sea selection length")
	}
	items, e := store.Items(context.Background(), role)
	if e != nil {
		return catalog.Dungeon{}, e
	}
	fame, _ := wornFameForRole567(role, items, level)
	id := binary.LittleEndian.Uint32(body)
	var total uint64
	for _, d := range r.Dungeons.Dungeons {
		if d.ID == id {
			total += uint64(d.MazeWeight)
		}
	}
	if total == 0 {
		return catalog.Dungeon{}, fmt.Errorf("sea route missing")
	}
	return chooseSeaRoute567(r, town, level, fame, body, rand.Uint64N(total))
}

func seaGatePackets567(r catalog.SeaRoutes567, town *world.Session) ([]gamewire.RaidPacket, error) {
	if !seaGate567(r, town) {
		return nil, nil
	}
	p, e := seaPermissions567(r)
	if e != nil {
		return nil, e
	}
	return []gamewire.RaidPacket{{ID: 5, Body: p}}, nil
}
