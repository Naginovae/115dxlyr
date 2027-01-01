package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

type orderTransition struct {
	next       *tutorial.Session
	gate, town bool
	packets    []tutorial.Packet
}

func orderOption(cmd uint16, body []byte, dungeon uint32) (byte, error) {
	switch cmd {
	case 45:
		// In the road every C45, including (0,0), may be a late room
		// transfer. Only explicit replay actions may charge another entry.
		if len(body) == 128 && dungeon != catalog.PrimevalRoadDungeonID {
			return 0, nil
		}
	case 2062:
		return 5, gamewire.OrderCrossing(body, dungeon)
	case 72:
		if len(body) >= 3 && len(body) <= 16 && body[0] == 1 && body[2] <= 1 && gamewire.OrderNavigation(body[1]) != nil {
			for _, v := range body[3:] {
				if v != 0 {
					return 0, fmt.Errorf("unsupported order navigation padding")
				}
			}
			return body[1], nil
		}
	}
	return 0, fmt.Errorf("invalid order navigation command %d", cmd)
}

func orderAck(option byte) tutorial.Packet {
	return tutorial.Packet{Name: "order_navigation", Kind: 1, ID: 72, Body: gamewire.OrderNavigation(option)}
}

func orderMessage(message string) tutorial.Packet {
	body, err := gamewire.OrderNotice(message)
	if err != nil {
		body, _ = gamewire.OrderNotice("操作失败，请重新选择地下城。")
	}
	return tutorial.Packet{Name: "order_notice", ID: 488, Body: body}
}

func recoverOrderPackets(s *tutorial.Session) []tutorial.Packet {
	packets, _ := finishOrderDrops(s, false)
	return packets
}

// Recover only this run. An empty run would also claim other sessions' loot.
// A failed refresh after a committed admission must never abort the map change.
func finishOrderDrops(s *tutorial.Session, crossing bool) ([]tutorial.Packet, bool) {
	if s == nil || s.Order == nil || s.Store == nil || s.Run == "" {
		return nil, false
	}
	ctx := context.Background()
	deliver := s.Store.RecoverOrderDrops
	if s.OrderMail {
		deliver = s.Store.MailOrderDrops
	}
	sent, pending, err := deliver(ctx, s.Role, s.Run)
	var packets []tutorial.Packet
	if s.OrderMail && sent > 0 {
		packets = append(packets, orderMessage("未拾取的道具已补发，请查收邮件。"))
	}
	if pending > 0 || err != nil {
		message := "部分道具尚未补发，请清理背包后重新登录。"
		if s.OrderMail {
			message = "部分邮件尚未补发，请清理邮箱后重新登录。"
		}
		packets = append(packets, orderMessage(message))
	}
	if !crossing && (s.OrderMail || sent == 0) {
		return packets, false
	}
	inventory, err := mailInventory(ctx, s.Store, s.Role)
	if err != nil {
		return append(packets, orderMessage("背包刷新失败，请重新登录查看。")), false
	}
	inventory.Name = "order_inventory"
	return append(packets, tutorial.Packet(inventory)), true
}

func orderActor(actor uint16, state byte) tutorial.Packet {
	b := binary.LittleEndian.AppendUint16([]byte{1}, actor)
	return tutorial.Packet{Name: "order_actor_state", ID: 3, Body: append(b, state)}
}

func orderArea(s *tutorial.Session, town *world.Session) tutorial.Packet {
	p := town.Position
	return tutorial.Packet{Name: "order_gate_area", ID: 23, Body: gamewire.OrderGateArea(s.Actor, p.Town, p.X, p.Y)}
}

func orderPlacement(p []tutorial.Packet, s *tutorial.Session, town *world.Session) []tutorial.Packet {
	for _, v := range town.Placement() {
		p = append(p, tutorial.Packet(v))
	}
	return append(p, tutorial.Packet{Name: "order_fatigue", ID: 36, Body: gamewire.FatigueState(s.FatigueUsed, s.FatigueLimit)})
}

func leaveOrder(s *tutorial.Session, town *world.Session, option byte, p []tutorial.Packet) orderTransition {
	s.Exit()
	// Fatigue may have changed between the preview and the crossing request.
	if used, limit, err := s.Store.FatigueState(context.Background(), s.Role); err == nil {
		s.FatigueUsed, s.FatigueLimit = used, limit
	}
	p = orderPlacement(append(p, orderAck(option)), s, town)
	p = append(p, orderActor(s.Actor, 0))
	if option == 1 {
		p = append(p, orderArea(s, town),
			tutorial.Packet{Name: "order_gate_notice", ID: 26, Body: gamewire.OrderGateNotice()},
			tutorial.Packet{Name: "order_gate_selection", ID: 27, Body: gamewire.OrderGateSelection()},
			orderActor(s.Actor, 1))
	}
	return orderTransition{gate: option == 1, town: option == 2, packets: append(p, recoverOrderPackets(s)...)}
}

func retryOrder(s *tutorial.Session, town *world.Session, ds catalog.Dungeons, pool *catalog.OrderLoot, names *sql.DB, base string) (*tutorial.Session, []tutorial.Packet, error) {
	sel := make([]byte, 32)
	binary.LittleEndian.PutUint32(sel, s.Dungeon.ID)
	sel[9], sel[10] = 255, 255
	var d catalog.Dungeon
	var err error
	var needShard bool
	if s.PrimevalRoad != nil {
		qs, e := s.Store.Quests(context.Background(), s.Role, s.Gameplay.Source.Checksum)
		if e != nil {
			return nil, nil, e
		}
		d, needShard, err = selectRoadDungeon(s.PrimevalRoad, s.Store, s.Role, town, sel, qs)
	} else {
		d, err = selectOrderDungeon(s.Store, s.Role, ds, sel, town, town.Role.Level)
	}
	if err != nil {
		return nil, nil, err
	}
	next, err := tutorial.NewQuestDungeon(d, s.Actor)
	if err != nil {
		return nil, nil, err
	}
	next.Store, next.Role, next.Gameplay, next.RandomOptions = s.Store, s.Role, s.Gameplay, s.RandomOptions
	next.OnClear, next.FatigueLimit, next.FatigueUsed = s.OnClear, s.FatigueLimit, s.FatigueUsed
	next.NextDrop, next.OrderMail = s.NextDrop, s.OrderMail
	next.Run = fmt.Sprintf("%s-normal-%d", base, time.Now().UnixNano())
	if s.PrimevalRoad != nil {
		err = next.PreparePrimevalRoad(s.PrimevalRoad, town.Role.Name, needShard)
	} else {
		next.EntryCosts = orderEntryCosts(d, names)
		err = next.PrepareOrder(pool, town.Role.Name)
	}
	if err != nil {
		return nil, nil, err
	}
	// The initial CMD16 path is the single point that actually charges entry.
	start, err := next.Handle(16, sel)
	if err != nil {
		return nil, nil, err
	}
	return next, start, nil
}

func orderResult(s *tutorial.Session, town *world.Session, ds catalog.Dungeons, pool *catalog.OrderLoot, names *sql.DB, base string, cmd uint16, body []byte) (orderTransition, error) {
	if s == nil || s.Order == nil || !s.Active || (!orderDungeonID(s.Dungeon.ID) && !(s.PrimevalRoad != nil && s.Dungeon.ID == catalog.PrimevalRoadDungeonID)) || town == nil || town.Role.ID != s.Role || s.Store == nil || s.Run == "" {
		return orderTransition{}, fmt.Errorf("order navigation outside settled run")
	}
	option, err := orderOption(cmd, body, s.Dungeon.ID)
	if err != nil {
		return orderTransition{}, err
	}
	// Explicit return to town is abandonment, not settlement. On the abyss
	// route the client can offer this even before the result is committed.
	// Keep retry, gate, crossing and other content's settlement gates intact.
	if option != 3 && (!s.Completed || len(s.ResultPackets) == 0) {
		if cmd == 72 && option == 2 && orderDungeonID(s.Dungeon.ID) {
			return leaveOrder(s, town, 2, nil), nil
		}
		return orderTransition{}, fmt.Errorf("order navigation before settlement")
	}
	crossing := cmd == 2062
	deny := func(err error) orderTransition {
		var p []tutorial.Packet
		if crossing {
			p = append(p, tutorial.Packet{Name: "order_crossing_failed", Kind: 1, ID: 2062, Body: make([]byte, 16)})
		}
		message := "无法再次入场，请重新选择地下城。"
		var denied *characters.DungeonEntryDenied
		if errors.As(err, &denied) {
			message = denied.Message
		}
		return leaveOrder(s, town, 2, append(p, orderMessage(message)))
	}
	switch option {
	case 1, 2:
		return leaveOrder(s, town, option, nil), nil
	case 3:
		return orderTransition{packets: []tutorial.Packet{orderAck(option)}}, nil
	case 5:
		if !crossing {
			if err = s.Store.CheckDungeonEntry(context.Background(), s.Role, s.Dungeon.EntryFatigue, s.EntryCosts); err != nil {
				return deny(err), nil
			}
			return orderTransition{packets: []tutorial.Packet{orderAck(option)}}, nil
		}
	}
	next, start, err := retryOrder(s, town, ds, pool, names, base)
	if err != nil {
		return deny(err), nil
	}
	s.Exit()
	recovered, snapshot := finishOrderDrops(s, crossing)
	if !crossing {
		p := append([]tutorial.Packet{orderAck(0)}, start...)
		return orderTransition{next: next, packets: append(p, recovered...)}, nil
	}
	p := orderPlacement([]tutorial.Packet{{Name: "order_reentry", ID: 2281, Body: gamewire.OrderReentryState()}}, next, town)
	p = append(p, orderArea(next, town), tutorial.Packet{Name: "order_reentry_selection", ID: 27, Body: gamewire.OrderReentrySelection()})
	p = append(p, recovered...)
	for _, v := range start {
		// On a snapshot failure, preserve at least the committed ticket deltas.
		if v.ID == 28 || v.ID == 2853 || v.ID == 29 || v.ID == 14 && !snapshot {
			p = append(p, v)
		}
	}
	ack := make([]byte, 16)
	ack[0] = 1
	p = append(p, tutorial.Packet{Name: "order_crossing", Kind: 1, ID: 2062, Body: ack}, orderActor(next.Actor, 1))
	return orderTransition{next: next, packets: p}, nil
}
