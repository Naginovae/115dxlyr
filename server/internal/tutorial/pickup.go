package tutorial

import (
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// CN expects the failure response even for stale objects. Error 4 means the
// item could not be delivered, error 21 means the target is no longer valid.
func PickupRefusal(code uint16) Packet {
	body := make([]byte, 8)
	binary.LittleEndian.PutUint16(body[1:], code)
	return Packet{"pickup_refused", 1, 43, body}
}

func (s *Session) Pickup(b []byte) ([]Packet, error) {
	// Only the object key comes from the request. The room, recipient,
	// item definition and quantity belong to the server's current run.
	if s == nil || s.Store == nil || !s.Active || !s.Loaded || s.PlayerDead() || s.Room.ID == 0 ||
		s.Run == "" || s.Actor == 0 || s.Actor == 0xffff || s.Role != int64(s.Actor) || len(b) < 21 || len(b) > 32 {
		return []Packet{PickupRefusal(21)}, nil
	}
	object := binary.LittleEndian.Uint32(b)
	drop, ok := s.Drops[object]
	if object == 0 || !ok || drop.Map != s.Room.ID {
		return []Packet{PickupRefusal(21)}, nil
	}
	// Keep pickups available in the result window until the player actually
	// leaves the room. Repeated gold notices would reapply the client delta.
	ctx := context.Background()
	if drop.Gold > 0 {
		packets := []Packet{{"gold_pickup_ack", 1, 43, []byte{1}}}
		if drop.Collected {
			return packets, nil
		}
		_, fresh, err := s.Store.CollectGoldOnce(ctx, s.Role, fmt.Sprintf("gold:%s:%d", s.Run, object), drop.Gold)
		if err != nil {
			return []Packet{PickupRefusal(4)}, nil
		}
		drop.Collected = true
		s.Drops[object] = drop
		if fresh {
			// Sending an immediate NOTI14 wallet total hides the gold animation.
			packets = append(packets, Packet{"gold_pickup_completed", 0, 39, gamewire.GoldPickupNotice(object, s.Actor, drop.Gold)})
		}
		return packets, nil
	}

	packets := []Packet{{"tutorial_pickup_ack", 1, 43, []byte{1}}}
	if !drop.Collected {
		stored, err := s.collectDrop(ctx, object, drop)
		if err != nil {
			// No receipt or scene-state change on a failed transaction. A later
			// click after freeing space must still be able to collect this object.
			return []Packet{PickupRefusal(4)}, nil
		}
		drop.Collected = true
		drop.BagSlot = stored[0].Slot
		s.Drops[object] = drop
		var update []byte
		if drop.Template == 1 {
			update = gamewire.ReviveCoinUpdate(stored[0].Quantity)
		} else {
			rows := make([]gamewire.ItemRecord, len(stored))
			for i, item := range stored {
				rows[i] = gamewire.StoredItemRecord(item)
			}
			update = gamewire.ItemList(0, rows, false)
		}
		packets = append(packets, Packet{"tutorial_bag_item", 0, 14, update})
	}
	if drop.Order {
		return append([]Packet{
			{"order_pickup_completed", 0, 39, gamewire.OrderPickupNotice(object, s.Actor, drop.BagSlot)},
			{"order_pickup_ack", 1, 43, gamewire.OrderPickupAck()},
		}, packets[1:]...), nil
	}
	return append(packets, Packet{"tutorial_pickup_completed", 0, 39, gamewire.PickupNotice(object, s.Actor, drop.BagSlot)}), nil
}

func (s *Session) collectDrop(ctx context.Context, object uint32, drop Drop) ([]characters.Item, error) {
	def := drop.Definition
	if drop.Order {
		if drop.Template == 0 || def != nil && def.ID != drop.Template {
			return nil, fmt.Errorf("invalid order drop definition")
		}
		// For paid runs the stored roll owns the count and the one-time
		// choice between ground pickup and later recovery.
		stored, err := s.Store.CollectOrderDrop(ctx, s.Role, s.Run, object)
		if err != nil {
			return nil, err
		}
		return []characters.Item{stored}, nil
	}
	if def == nil && s.Gameplay != nil {
		if item, ok := s.Gameplay.Items[drop.Template]; ok {
			def = &item
		}
	}
	if def == nil || drop.Template == 0 || def.ID != drop.Template {
		return nil, fmt.Errorf("unknown source item %d", drop.Template)
	}
	origin := fmt.Sprintf("pickup:%s:%d", s.Run, object)
	if def.Stackable {
		lo, hi, ok := characters.StackableSlotRange(def.Kind)
		if !ok {
			return nil, fmt.Errorf("picked drop %d kind %q has no sourced bag page", def.ID, def.Kind)
		}
		return s.Store.CollectStackableCount(ctx, s.Role, origin, def.ID, max(1, drop.Count), def.StackLimit, [2]uint16{lo, hi})
	}
	if drop.Count > 1 {
		return nil, fmt.Errorf("multiple equipment instances in one scene drop")
	}
	stored, err := s.Store.Collect(ctx, s.Role, origin, def.ID, def.Durability)
	if err != nil {
		return nil, err
	}
	return []characters.Item{stored}, nil
}
