package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// StartMap runs only after the countdown. The staging room has no costs,
// actors, drops, or quest callbacks. It cannot be settled as an ordinary run.
func (m *raidSession) enter(now time.Time, home catalog.Dungeon, role int64, pos characters.Position) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if m.readyAt.IsZero() || now.Before(m.readyAt) || m.roster.State != 1 || role != int64(m.roster.Actor) || home.ID != 100005122 || !home.NoFatigue || pos.Town != 244 {
		return nil, nil, fmt.Errorf("Michaela countdown or owner mismatch")
	}
	scene, install, err := m.scene(home, pos)
	if err != nil {
		return nil, nil, err
	}
	packets, err := gamewire.MichaelaWorldPackets(m.roster, now, home.ID)
	if err != nil {
		return nil, nil, err
	}
	packets = append(packets, install...)
	packets = append(packets, gamewire.RaidPacket{ID: 571, Body: gamewire.MichaelaEntered(home.ID, m.roster.Actor)})
	m.readyAt = time.Time{}
	m.started = now
	m.roster.State = 2
	return scene, packets, nil
}

func (m *raidSession) scene(d catalog.Dungeon, pos characters.Position) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if !d.NoFatigue || !d.NoExperience || pos.Town == 0 || m.roster.Actor == 0 {
		return nil, nil, fmt.Errorf("invalid raid map or owner")
	}
	scene, err := tutorial.NewQuestDungeon(d, m.roster.Actor)
	if err != nil {
		return nil, nil, err
	}
	scene.Role = int64(m.roster.Actor)
	scene.Raid = true
	room, err := scene.Start()
	if err != nil {
		return nil, nil, err
	}
	state := gamewire.RaidPacket{ID: 3, Body: append(binary.LittleEndian.AppendUint16([]byte{1}, m.roster.Actor), 1)}
	packets := []gamewire.RaidPacket{{ID: 23, Body: gamewire.UserArea(m.roster.Actor, pos.Town, 255, pos.X, pos.Y)}, {ID: 26, Body: []byte{0}}, {ID: 27, Body: make([]byte, 45)}, state}
	if m.rule.Raid == 13 {
		packets = packets[:3]
	}
	for _, v := range room {
		packets = append(packets, gamewire.RaidPacket{Kind: v.Kind, ID: v.ID, Body: v.Body})
	}
	return scene, append(packets, state), nil
}

func michaelaTownPackets(role characters.Role, pos characters.Position, ack bool) []gamewire.RaidPacket {
	actor := uint16(role.ID)
	out := []gamewire.RaidPacket{{ID: 36, Body: gamewire.FatigueState(role.FatigueUsed, role.Fatigue)}}
	if ack {
		out = append(out, gamewire.RaidPacket{Kind: 1, ID: 42, Body: []byte{1}})
	}
	return append(out,
		gamewire.RaidPacket{ID: 23, Body: gamewire.UserArea(actor, pos.Town, pos.Area, pos.X, pos.Y)},
		gamewire.RaidPacket{ID: 24, Body: gamewire.AreaUsers(actor, pos.Town, pos.Area, pos.X, pos.Y)},
		gamewire.RaidPacket{ID: 3, Body: append(binary.LittleEndian.AppendUint16([]byte{1}, actor), 0)})
}

// A location is a node on the current raid board, never a client-provided
// dungeon ID. Resolve it against the same weekly snapshot as the roster.
func (m *raidSession) travel(now time.Time, current *tutorial.Session, town *world.Session, home catalog.Dungeon, stages map[uint32]catalog.Dungeon, id uint16, p []byte) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if m.roster.State != 2 || m.started.IsZero() || now.Before(m.started) || town == nil || !town.Transient || town.Position.Town != 244 || town.Role.ID != int64(m.roster.Actor) || home.ID != 100005122 {
		return nil, nil, entryDenied("请先在米歇尔攻坚频道开战。")
	}
	if current != nil && (!current.Raid || !current.Active || current.Role != town.Role.ID || current.Actor != m.roster.Actor || m.atCamp) {
		return nil, nil, fmt.Errorf("unexpected active scene")
	}
	if id == 72 && gamewire.IsMichaelaRetreat(p) {
		if m.atCamp && current == nil && m.location == 0 {
			return nil, []gamewire.RaidPacket{gamewire.MichaelaRetreatAck()}, nil
		}
		if current != nil && !current.RaidRoomCleared {
			expected, ok := m.roster.MichaelaTarget(m.location, m.started)
			if !current.Loaded || !ok || expected != current.Dungeon.ID || stages[expected].ID != expected {
				return nil, nil, entryDenied("当前不在可撤退的作战地点。")
			}
			camp := michaelaTownPackets(town.Role, town.Position, false)
			packets, err := m.roster.MichaelaRetreat(expected, m.location, current.RaidExitLife(), camp, now.Sub(m.started))
			if err != nil {
				return nil, nil, err
			}
			current.Exit()
			m.location, m.atCamp = 0, true
			return nil, packets, nil
		}
	}
	ack := []gamewire.RaidPacket{{Kind: 1, ID: 2367, Body: []byte{1}}}
	location := uint32(1)
	if id == 2367 {
		if current != nil && !current.Loaded && m.location != 0 && len(p) == 16 && bytes.Equal(p[13:], []byte{0, 0, 0}) {
			return nil, ack, nil
		}
		var err error
		location, err = gamewire.DecodeMichaelaLocation(p)
		if err != nil {
			return nil, nil, err
		}
	} else if current == nil || m.location == 0 || !((id == 42 && len(p) == 0) || (current.RaidRoomCleared && (id == 46 || id == 72) && len(p) >= 16)) {
		return nil, nil, fmt.Errorf("not a raid room exit")
	}
	if current == nil && (m.location != 0 || location != 1 && !m.atCamp) {
		return nil, nil, entryDenied("请先返回米歇尔攻坚等候室。")
	}
	if current == nil && location == 1 {
		scene, install, err := m.scene(home, town.Position)
		if err != nil {
			return nil, nil, err
		}
		if m.atCamp {
			packets, err := m.roster.MichaelaFromCamp(home.ID, location, install, now.Sub(m.started))
			if err != nil {
				return nil, nil, err
			}
			m.atCamp = false
			return scene, packets, nil
		}
		packets := append(ack, install...)
		return scene, append(packets, gamewire.RaidPacket{ID: 571, Body: gamewire.MichaelaEntered(home.ID, m.roster.Actor)}), nil
	}
	if location == 1 && current != nil && current.Dungeon.ID == home.ID || location == m.location && m.location != 0 {
		return nil, ack, nil
	}
	target := home
	node := m.location
	if location != 1 {
		if current != nil && (current.Dungeon.ID != home.ID || !current.Loaded) || m.location != 0 {
			return nil, nil, entryDenied("请先返回攻坚等候室再选择作战地点。")
		}
		single := m.roster.Request.Options[4] == 2
		index, ok := m.roster.MichaelaTarget(location, m.started)
		if !ok {
			return nil, nil, entryDenied("该地点暂不在当前攻坚阶段的可进入范围。")
		}
		target, ok = stages[index]
		if !ok || target.ID != index {
			if single {
				return nil, nil, entryDenied("缺少本周专属单人地图，请退团后选择普通模式一人建团。")
			}
			return nil, nil, entryDenied("当前缺少这个作战地点的地图数据。")
		}
		node = location
	} else if node == 0 || stages[current.Dungeon.ID].ID != current.Dungeon.ID {
		return nil, nil, fmt.Errorf("missing raid origin")
	}
	scene, install, err := m.scene(target, town.Position)
	if err != nil {
		return nil, nil, err
	}
	var packets []gamewire.RaidPacket
	if current == nil {
		packets, err = m.roster.MichaelaFromCamp(target.ID, node, install, now.Sub(m.started))
	} else {
		packets, err = m.roster.MichaelaTravelPackets(current.Dungeon.ID, target.ID, node, install, now.Sub(m.started))
	}
	if err != nil {
		return nil, nil, err
	}
	if id != 2367 {
		// Room exits share the participant changes but have no C2367 request.
		packets = packets[1:]
		if id == 42 {
			packets = append([]gamewire.RaidPacket{{Kind: 1, ID: 42, Body: []byte{1}}}, packets...)
		}
	}
	if current != nil {
		if alive := current.RaidExitLife(); len(alive) > 0 {
			packets = append([]gamewire.RaidPacket{{ID: 32, Body: alive}}, packets...)
		}
		current.Exit()
	}
	m.atCamp = false
	if target.ID == home.ID {
		m.location = 0
	} else {
		m.location = node
	}
	return scene, packets, nil
}
