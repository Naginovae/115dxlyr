package tutorial

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// PrepareOrder validates and freezes a single layout-specific roll before
// admission. Only a kill in the paid run can create collectible objects.
func (s *Session) PrepareOrder(pool *catalog.OrderLoot, name string) error {
	if s.Active || !s.Normal || s.Raid || s.Gameplay == nil || s.Order != nil || !pool.Supports(s.Dungeon.ID) {
		return fmt.Errorf("invalid order dungeon preparation")
	}
	roll, err := pool.Roll(s.Dungeon, s.dropRandom)
	if err != nil {
		return err
	}
	if gamewire.OrderBoundaryReward(roll.PrimerGrade, roll.OathGrade, roll.RewardBoostIndex) == nil {
		return fmt.Errorf("invalid order reward grades")
	}
	if s.Dungeon.ID == 100005014 && pool.NativeOmen() {
		if s.Store == nil || s.Role <= 0 {
			return fmt.Errorf("missing omen owner")
		}
		before, err := s.Store.LoadOrderOmen(context.Background(), s.Role)
		if err != nil {
			return err
		}
		decision, _, err := pool.PrepareOmen(before, s.dropRandom)
		if err != nil {
			return err
		}
		if err = s.prepareGroundRewards(roll, name); err != nil {
			return err
		}
		s.orderOmen = &decision
		return nil
	}
	return s.prepareGroundRewards(roll, name)
}

// The CN event uses the same persisted scene drops and result window.
// The Order-specific grade, boost and progression notices stay separate.
func (s *Session) PreparePrimevalRoad(road *catalog.PrimevalRoad, name string, needShard bool) error {
	if road == nil || road.Loot == nil || s.Active || !s.Normal || s.Raid || s.Gameplay == nil || s.Order != nil ||
		s.Dungeon.ID != catalog.PrimevalRoadDungeonID || len(s.EntryCosts) != 0 || !s.Dungeon.FatigueStartOnly || s.Dungeon.EntryFatigue == 0 {
		return fmt.Errorf("invalid primeval road session")
	}
	roll, err := road.Loot.Roll(s.Dungeon.MazeIndex, s.dropRandom)
	if err != nil {
		return err
	}
	matches := 0
	for _, m := range s.Room.Monsters {
		if m.Template == roll.Boss && m.Rank == 3 && m.Team != 0 {
			matches++
		}
	}
	if matches != 1 {
		return fmt.Errorf("road maze %d lacks unique objective %d", s.Dungeon.MazeIndex, roll.Boss)
	}
	if needShard && roll.Boss == road.Loot.Crack[0] {
		roll.Rewards = append(roll.Rewards, catalog.OrdinaryReward{Item: catalog.RoadQuestItem, Count: 1})
	}
	if err := s.prepareGroundRewards(roll, name); err != nil {
		return err
	}
	s.PrimevalRoad = road
	s.OrderMail = true
	return nil
}

func (s *Session) prepareGroundRewards(roll catalog.OrderLootRoll, name string) error {
	encoded, err := gamewire.OrderSettlementName(name)
	if err != nil {
		return err
	}
	var items []characters.MailAttachment
	for _, reward := range roll.Rewards {
		def, ok := s.Gameplay.Items[reward.Item]
		if !ok || def.ID != reward.Item || reward.Count == 0 {
			return fmt.Errorf("missing order reward %d", reward.Item)
		}
		limit := uint32(1)
		if def.Stackable {
			if _, _, ok := characters.StackableSlotRange(def.Kind); !ok {
				return fmt.Errorf("invalid order reward page %d", def.ID)
			}
			limit = catalog.EffectiveStackLimit(def.StackLimit)
		}
		for left := reward.Count; left > 0; {
			if len(items) >= 255 {
				return fmt.Errorf("too many order objects")
			}
			count := min(left, limit)
			items = append(items, characters.MailAttachment{Equipment: !def.Stackable, Kind: def.Kind, Template: def.ID, Count: count, Durability: def.Durability, StackLimit: def.StackLimit})
			left -= count
		}
	}
	if len(items) == 0 || uint64(max(s.NextDrop, 8192))+uint64(len(items)) > 1<<32-1 {
		return fmt.Errorf("invalid order object range")
	}
	s.Order, s.orderItems, s.orderName = &roll, items, encoded
	return nil
}

func (s *Session) orderStateID() uint16 {
	if s.Dungeon.ID == 100005014 {
		return 2830
	}
	// 56.7.15 does not support the legacy boundary state/counter/grade trio.
	// Boundary entry still publishes the supported reward notice N2853.
	return 0
}

func (s *Session) orderDeath(entity uint16, empty []byte) ([]Packet, error) {
	monster := s.Room.Monsters[entity-4096]
	if s.PrimevalRoad != nil && s.Store != nil {
		if err := s.Store.RoadSearchKill(context.Background(), s.Role, s.Run, s.PrimevalRoad, monster.Template); err != nil {
			return nil, err
		}
	}
	body := empty
	var omenItems []characters.Item
	// The origin object may retire before the crack, but only after the
	// round trip. If the crack arrives first (or alone), keep its usual
	// payout. Only the ranked crack can clear the dungeon in either order.
	returned := s.PrimevalRoad != nil && s.originBranch != 0 && s.Room.ID == s.Dungeon.ClearMap
	originDrop := returned && monster.Template == primevalDropObject
	if monster.Template == s.Order.AuxiliaryBoss || monster.Template == s.Order.Boss || originDrop {
		var scene []gamewire.SceneItem
		// A solo abyss reward belongs to the admitted character even when
		// the last hit has no player source (for example, a scripted kill).
		objective := monster.Template == s.Order.Boss && monster.Rank == 3 && monster.Team != 0
		if (objective || originDrop) && (!returned || len(s.orderItems) != 0) {
			if s.Role != int64(s.Actor) || s.Store == nil {
				return nil, fmt.Errorf("missing solo order owner")
			}
			first := max(s.NextDrop, 8192)
			var err error
			if s.orderOmen != nil {
				omenItems, err = s.Store.RecordOrderOmenDrops(context.Background(), s.Role, s.Run, first, s.orderItems, s.orderOmen)
			} else {
				err = s.Store.RecordOrderDrops(context.Background(), s.Role, s.Run, first, s.orderItems, s.PrimevalRoad)
			}
			if err != nil {
				return nil, err
			}
			s.Drops = make(map[uint32]Drop, len(s.orderItems))
			for i, item := range s.orderItems {
				object, slot := first+uint32(i), uint16(i+1)
				row := gamewire.EquipmentRecord(slot, item.Template, item.Durability)
				if !item.Equipment {
					binary.LittleEndian.PutUint32(row[6:], item.Count)
				}
				scene = append(scene, gamewire.SceneItem{Object: object, Owner: s.Actor, Record: row})
				s.Drops[object] = Drop{Map: s.Room.ID, Template: item.Template, Count: item.Count, SceneSlot: slot, Order: true}
			}
			s.NextDrop, s.NextSceneSlot = first+uint32(len(scene)), uint32(len(scene))+1
			if returned {
				// Consume the frozen roll only after it was persisted. A second
				// actor must not replace the existing drops or their pickup state.
				s.orderItems = nil
			}
		}
		body = gamewire.OrderMonsterDrops(entity, scene)
	}
	packets := []Packet{{"order_death_ack", 1, 39, []byte{1}}, {"order_monster_retired", 0, 38, body}}
	if len(omenItems) > 0 {
		rows := make([]gamewire.ItemRecord, len(omenItems))
		for i, item := range omenItems {
			rows[i] = gamewire.StoredItemRecord(item)
		}
		packets = append(packets, Packet{"order_omen_bag", 0, 14, gamewire.ItemList(0, rows, false)})
	}
	return packets, nil
}

// The abyss awards its loot on the ground. Result and card packets are
// display only, including duplicate requests after a slow client animation.
func (s *Session) orderSettlement(id uint16, b []byte) ([]Packet, error) {
	ctx := context.Background()
	if id == 46 {
		if len(b) < 16 || len(b) > 256 {
			return nil, fmt.Errorf("invalid order result")
		}
		if s.ResultPackets != nil {
			return s.ResultPackets, nil
		}
		xp, err := s.Store.TotalExperience(ctx, s.Role)
		if err != nil {
			return nil, err
		}
		level := s.Gameplay.Level(xp)
		points, err := s.Store.RemainingSkillPoints(ctx, s.Role, level, *s.Gameplay)
		if err != nil {
			return nil, err
		}
		var elapsed uint32
		if !s.StartedAt.IsZero() {
			elapsed = uint32(time.Since(s.StartedAt).Milliseconds())
		}
		var ordinary, bosses uint32
		for _, m := range s.Room.Monsters {
			if !s.Dead[uint16(4096+m.Row)] || m.Rank >= 5 && m.Rank <= 9 {
				continue
			}
			if m.Rank == 3 {
				bosses++
			} else {
				ordinary++
			}
		}
		s.ResultPackets = []Packet{
			{"order_play_result", 0, 34, gamewire.OrderPlayResult(s.Actor, elapsed)},
			{"order_no_cards", 0, 35, gamewire.OrderClearReward(ordinary, bosses)},
			{"order_experience", 0, 37, gamewire.ExperiencePoints(level, xp, points)},
			{"order_result_name", 0, 1363, s.orderName},
			{"order_result_end", 0, 364, []byte{1, 3, 0, 0, 0, 0, 0, 0}},
		}
		return s.ResultPackets, nil
	}
	if s.ResultPackets == nil {
		return nil, fmt.Errorf("order settlement before result")
	}
	if id == 1426 && len(b) == 0 {
		id, b = 71, []byte{0}
	}
	if id < 69 || id > 71 || id != 71 && len(b) != 0 || id == 71 && (len(b) > 16 || len(b) > 0 && b[0] > 7) {
		return nil, fmt.Errorf("invalid order card request")
	}
	s.CardPhase = max(s.CardPhase, byte(id-68))
	out := []Packet{{"order_card_ack", 1, id, gamewire.OrderCardAck(id)}}
	if id == 70 {
		if err := s.Store.CheckDungeonEntry(ctx, s.Role, s.Dungeon.EntryFatigue, s.EntryCosts); err != nil {
			msg := "请检查入场材料和疲劳值。"
			var denied *characters.DungeonEntryDenied
			if errors.As(err, &denied) {
				msg = denied.Message
			}
			if body, err := gamewire.OrderNotice(msg); err == nil {
				out = append(out, Packet{"order_retry_notice", 0, 488, body})
			}
		} else {
			for i := 0; i < 2; i++ {
				body := make([]byte, 16)
				body[0] = 9
				out = append(out, Packet{"order_retry_available", 0, 261, body})
			}
		}
	}
	return out, nil
}

func (s *Session) orderAbyssState(cleared bool) []byte {
	if s.orderOmen != nil {
		return gamewire.OrderOmenState(s.orderOmen.After.Held, cleared)
	}
	return gamewire.OrderAbyssState(cleared)
}
func (s *Session) orderAbyssCounter() []byte {
	if s.orderOmen != nil {
		return gamewire.OrderOmenCounter(s.orderOmen.After.Held, s.orderOmen.After.Clears)
	}
	return gamewire.OrderAbyssCounter()
}
