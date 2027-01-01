package tutorial

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"time"
)

func ArbitratorProgressPacket567(p characters.ArbitratorProgress567) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, p.Gauge)
	binary.LittleEndian.PutUint32(b[4:], p.Safety)
	return b
}
func ArbitratorPreviewPacket567(v byte) []byte { b := make([]byte, 13); b[0], b[1] = v, v; return b }
func ArbitratorSelection567(b []byte) bool {
	if len(b) != 32 || binary.LittleEndian.Uint32(b) != catalog.Arbitrator567ID || b[4] > 1 || b[7] > 1 || b[9] != 255 || b[10] != 255 {
		return false
	}
	for i := 5; i < len(b); i++ {
		if i != 7 && i != 9 && i != 10 && b[i] != 0 {
			return false
		}
	}
	return true
}
func ArbitratorExit567(b []byte) bool {
	if len(b) != 16 || b[0] != 1 || b[1] > 2 || b[2] > 1 {
		return false
	}
	for _, x := range b[3:] {
		if x != 0 {
			return false
		}
	}
	return true
}
func (s *Session) StartArbitrator567(b []byte) ([]Packet, error) {
	if !ArbitratorSelection567(b) || s.Arbitrator == nil || s.Store == nil || s.Role != int64(s.Actor) || s.Dungeon.ID != catalog.Arbitrator567ID {
		return nil, fmt.Errorf("invalid arbitrator selection")
	}
	s.Dungeon.Difficulty = b[4]
	s.Dungeon.NoFatigue = true
	packets, e := s.Start()
	if e != nil {
		return nil, e
	}
	entry, e := s.Store.BeginArbitrator567(context.Background(), s.Role, s.Run, s.Dungeon.MazeIndex, b[4], s.Arbitrator)
	if e != nil {
		s.Exit()
		return nil, e
	}
	s.ArbEntry = &entry
	s.FatigueUsed, s.FatigueLimit = entry.Receipt.Used, entry.Receipt.Limit
	out := []Packet{{"arbitrator_select", 1, 16, []byte{1}}}
	for _, item := range entry.Receipt.Items {
		row := gamewire.StoredItemRecord(item)
		if item.Quantity == 0 {
			row = gamewire.EmptyItemRecord(item.Slot)
		}
		out = append(out, Packet{"arbitrator_ticket", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)})
	}
	out = append(out, Packet{"arbitrator_fatigue", 0, 36, gamewire.FatigueState(s.FatigueUsed, s.FatigueLimit)})
	for _, p := range packets {
		if p.ID == 29 {
			out = append(out, Packet{"arbitrator_preview", 0, 1766, ArbitratorPreviewPacket567(entry.Preview)})
		}
		out = append(out, p)
	}
	return out, nil
}
func (s *Session) arb567(id uint16, b []byte) ([]Packet, error) {
	ctx := context.Background()
	if !s.Active || s.ArbEntry == nil {
		return nil, fmt.Errorf("arbitrator not admitted")
	}
	switch id {
	case 45:
		if !s.Loaded || s.PlayerDead() || s.Room.X != 0 || len(b) != 128 || b[0] != 1 || b[1] != 0 {
			return nil, fmt.Errorf("arbitrator exit not permitted")
		}
		return s.moveRoom(1, 0, true)
	case 39:
		if !s.Loaded || s.PlayerDead() || s.Room.ID != s.Dungeon.ClearMap || len(b) < 64 || len(b) > 4096 {
			return nil, fmt.Errorf("invalid arbitrator death")
		}
		entity := binary.LittleEndian.Uint16(b)
		if entity < 4096 || int(entity-4096) >= len(s.Room.Monsters) {
			return nil, fmt.Errorf("arbitrator unknown entity")
		}
		if s.Dead == nil {
			s.Dead = map[uint16]bool{}
		}
		out := []Packet{{"arbitrator_death_ack", 1, 39, []byte{1}}}
		if s.Dead[entity] {
			return out, nil
		}
		m := s.Room.Monsters[entity-4096]
		for _, row := range s.Room.Monsters {
			if m.HellOrder > 0 && row.HellOrder < m.HellOrder && !s.Dead[uint16(4096+row.Row)] {
				return nil, fmt.Errorf("arbitrator prior wave alive")
			}
		}
		var scene []gamewire.SceneItem
		if m.HellOrder == 2 && m.Template == 109016039 {
			r, e := s.Store.FinishArbitrator567(ctx, s.Role, s.Run)
			if e != nil {
				return nil, e
			}
			s.Drops = map[uint32]Drop{}
			for i, a := range r.Rewards {
				obj := 8192 + uint32(i)
				slot := uint16(i + 1)
				state := a.State
				binary.LittleEndian.PutUint16(state[:], slot)
				scene = append(scene, gamewire.SceneItem{Object: obj, Owner: s.Actor, Record: gamewire.ItemRecord(state)})
				s.Drops[obj] = Drop{Map: s.Room.ID, Template: a.Template, Count: a.Count, SceneSlot: slot}
			}
			s.Completed = true
			s.BossTarget = entity
			s.ArbEntry = &r
		}
		s.Dead[entity] = true
		if s.RoomDead == nil {
			s.RoomDead = map[uint32]map[uint16]bool{}
		}
		s.RoomDead[s.Room.ID] = s.Dead
		out = append(out, Packet{"arbitrator_monster_retired", 0, 38, gamewire.OrderMonsterDrops(entity, scene)})
		if s.Completed {
			out = append(out, Packet{"arbitrator_progress", 0, 2436, ArbitratorProgressPacket567(s.ArbEntry.After)}, Packet{"arbitrator_clear", 0, 31, make([]byte, 4)})
			if s.BossCheckRequested {
				out = append(out, Packet{"arbitrator_boss_confirmed", 0, 115, binary.LittleEndian.AppendUint16([]byte{1, 1}, entity)})
			}
		}
		return out, nil
	case 117:
		if !s.Loaded || (len(b) != 48 && len(b) != 56) || binary.LittleEndian.Uint16(b) != s.Actor || s.Room.ID != s.Dungeon.ClearMap || binary.LittleEndian.Uint16(b[2:]) != uint16(4096+len(s.Room.Monsters)-1) {
			return nil, fmt.Errorf("invalid arbitrator boss check")
		}
		s.BossCheckRequested = true
		if s.Completed {
			return []Packet{{"arbitrator_boss_confirmed", 0, 115, binary.LittleEndian.AppendUint16([]byte{1, 1}, s.BossTarget)}}, nil
		}
		return nil, nil
	case 43:
		if !s.Loaded || s.PlayerDead() || len(b) < 21 || len(b) > 32 {
			return []Packet{PickupRefusal(21)}, nil
		}
		obj := binary.LittleEndian.Uint32(b)
		d, ok := s.Drops[obj]
		if !ok || d.Map != s.Room.ID {
			return []Packet{PickupRefusal(21)}, nil
		}
		if d.Collected {
			return []Packet{{"arbitrator_pickup_ack", 1, 43, []byte{1}}}, nil
		}
		item, e := s.Store.CollectArbitrator567(ctx, s.Role, s.Run, obj)
		if e != nil {
			return []Packet{PickupRefusal(4)}, nil
		}
		d.Collected = true
		d.BagSlot = item.Slot
		s.Drops[obj] = d
		return []Packet{{"arbitrator_pickup_ack", 1, 43, []byte{1}}, {"arbitrator_bag", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(item)}, false)}, {"arbitrator_pickup_notice", 0, 39, gamewire.PickupNotice(obj, s.Actor, item.Slot)}}, nil
	case 46:
		if !s.Completed || len(b) < 16 || len(b) > 256 {
			return nil, fmt.Errorf("arbitrator no clear")
		}
		if s.ResultPackets == nil {
			s.ResultPackets = []Packet{{"arbitrator_result", 0, 34, gamewire.OrderPlayResult(s.Actor, uint32(time.Since(s.StartedAt).Milliseconds()))}, {"arbitrator_no_cards", 0, 35, gamewire.OrderClearReward(uint32(len(s.Dead)-1), 1)}}
		}
		return s.ResultPackets, nil
	case 69, 70, 71, 1426:
		if s.ResultPackets == nil {
			return nil, fmt.Errorf("arbitrator no result")
		}
		if id == 1426 && len(b) == 0 {
			id = 71
			b = []byte{0}
		}
		if id < 69 || id > 71 || id != 71 && len(b) != 0 || id == 71 && (len(b) > 16 || len(b) > 0 && b[0] > 7) {
			return nil, fmt.Errorf("arbitrator invalid card")
		}
		return []Packet{{"arbitrator_card_ack", 1, id, gamewire.OrderCardAck(id)}}, nil
	}
	return nil, fmt.Errorf("arbitrator command unsupported")
}
