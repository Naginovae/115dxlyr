package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

type shopMedicines struct {
	client  map[uint32]catalog.ShopMedicine
	fatigue catalog.FatiguePotions
}

func loadShopMedicines(a *pvf.Archive, shop catalog.CeraShop) (shopMedicines, error) {
	m := shopMedicines{client: make(map[uint32]catalog.ShopMedicine)}
	m.fatigue.Items = make(map[uint32]catalog.FatiguePotion)
	for _, p := range shop.Products {
		if p.ItemID == characters.ServerMegaphone {
			// This row is on the recovery shelf but is spent by C17.
			continue
		}
		if !p.Stackable || p.Section != "[recoveryitem]" && p.Kind != "[expert town potion]" || m.handles(p.ItemID) {
			continue
		}
		// Keep a negative entry so a missing action never reaches the generic
		// waste-item path, including when served from a catalog without scripts.
		m.client[p.ItemID] = catalog.ShopMedicine{}
		if a == nil || p.Script == "" {
			continue
		}
		s, err := catalog.ResolveScript(a, p.Script)
		if errors.Is(err, pvf.ErrFileNotFound) {
			continue
		}
		if err != nil {
			return m, fmt.Errorf("shop medicine %d: %w", p.ItemID, err)
		}
		if rule, err := catalog.ParseFatiguePotion(p.ItemID, s); err == nil {
			m.fatigue.Items[p.ItemID] = rule
		} else if rule, err := catalog.ParseShopMedicine(p.ItemID, s); err == nil {
			m.client[p.ItemID] = rule
		} else if rule, err := catalog.CNShopMedicine(a, p.ItemID, s); err == nil {
			m.client[p.ItemID] = rule
		} else if !errors.Is(err, catalog.ErrUnsupportedMedicine) {
			return m, fmt.Errorf("shop medicine effect %d: %w", p.ItemID, err)
		}
	}
	m.fatigue.Resolve = catalog.NewFatiguePotionResolver(a)
	return m, nil
}

func (m shopMedicines) handles(template uint32) bool {
	_, ok := m.client[template]
	return ok
}

// If no native effect or specialist handler is available, fail before
// checkout. Existing copies are kept intact by use44 as well.
func (m shopMedicines) checkPurchase(id uint32) error {
	if m.handles(id) && m.client[id].Template == 0 && m.fatigue.Items[id].Template == 0 {
		return catalog.ErrUnsupportedMedicine
	}
	return nil
}

func (m shopMedicines) use44(s *characters.Store, role int64, p []byte, dungeon bool, state *medicineSession, seq uint16, now time.Time, use ...characters.NightmareRecoveryUse) ([]entryPacket, uint16, uint16, error) {
	if len(p) != 16 || p[2] != 0 || p[15] != 0 || binary.LittleEndian.Uint32(p[11:]) != 0 {
		return nil, 0, 0, fmt.Errorf("invalid medicine request")
	}
	id, slot := binary.LittleEndian.Uint32(p[7:]), binary.LittleEndian.Uint16(p)
	rule := m.client[id]
	if rule.TownSpeedSeconds != 0 {
		if dungeon || state == nil {
			return nil, 0, 0, errTownMedicine
		}
		if state.active(role, now) {
			return nil, 0, 0, errSpeedActive
		}
	}
	if state != nil && role != 0 && state.lastRole == role && state.lastSeq == seq {
		return nil, 0, 0, errRepeatedMedicine
	}
	var item characters.Item
	var used, limit uint16
	var err error
	if fatigue, ok := m.fatigue.Items[id]; ok {
		item, used, limit, err = s.UseFatiguePotion(context.Background(), role, slot, fatigue, dungeon, now)
	} else if rule.Template != 0 {
		item, err = s.UseShopMedicine(context.Background(), role, slot, rule, now, use...)
	} else {
		return nil, 0, 0, catalog.ErrUnsupportedMedicine
	}
	if err != nil {
		return nil, 0, 0, err
	}
	ack := make([]byte, 32)
	ack[0] = 1
	copy(ack[1:], p[:11])
	if state != nil {
		state.lastRole, state.lastSeq = role, seq
		if rule.TownSpeedSeconds != 0 {
			state.speedRole, state.speedPercent = role, rule.TownSpeedPercent
			state.until = now.Add(time.Duration(rule.TownSpeedSeconds) * time.Second)
		}
	}
	if rule.RecoveryEffect != 0 {
		// The action reader needs a native effect definition. The absolute
		// N14 below always restores the purchased stack, including its ID.
		binary.LittleEndian.PutUint32(ack[8:], rule.RecoveryEffect)
	}
	row := gamewire.EmptyItemRecord(item.Slot)
	if item.Quantity != 0 {
		row = gamewire.StoredItemRecord(item)
	}
	out := []entryPacket{
		{"shop_medicine_used", 1, 44, ack},
		{"shop_medicine_inventory", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)},
	}
	if limit != 0 {
		out = append(out, entryPacket{"fatigue_potion_recovered", 0, 36, gamewire.FatigueState(used, limit)})
	}
	return out, used, limit, nil
}

func shopMedicineRefusal44(p []byte) []byte {
	out := make([]byte, 32)
	out[1] = 1
	if len(p) >= 11 {
		copy(out[3:], p[2:11])
	}
	return out
}

// CN56 appends the single-use count at offset 63 and pads the result to
// 80 bytes. Keep the CN55 decoder strict for the shared, no-target payload.
func (m shopMedicines) use507(s *characters.Store, role int64, p []byte, fallback catalog.FatiguePotions, dungeon bool, operationKey ...string) ([]entryPacket, uint16, uint16, error) {
	return m.use507At(s, role, p, fallback, dungeon, time.Now(), operationKey...)
}
func (m shopMedicines) use507At(s *characters.Store, role int64, p []byte, fallback catalog.FatiguePotions, dungeon bool, now time.Time, operationKey ...string) ([]entryPacket, uint16, uint16, error) {
	var key string
	if len(operationKey) > 0 {
		key = operationKey[0]
	}
	identity := append([]byte(nil), p...)
	cn56 := len(p) == 80
	if cn56 {
		if p[63] != 1 || binary.LittleEndian.Uint64(p[64:]) != 0 || binary.LittleEndian.Uint64(p[72:]) != 0 {
			return nil, 0, 0, fmt.Errorf("invalid medicine count")
		}
		p = append(append([]byte(nil), p[:63]...), 0)
	}
	packets, used, limit, err := useFatiguePotion55Once(s, role, p, m.fatigue, dungeon, now, key, identity, fallback)
	if err == nil && cn56 {
		// Acknowledge one consumed item before sending the absolute count.
		packets[0].Body = append(packets[0].Body, 1, 0, 0, 0, 0, 0, 0, 0)
	}
	return packets, used, limit, err
}

func shopMedicineRefusal507(p []byte) []byte {
	if len(p) != 80 {
		return characters.Refusal()
	}
	out := make([]byte, 16)
	out[1] = 1
	copy(out[3:6], p[:3])
	copy(out[6:10], p[7:11])
	return out
}

func medicineRefusal(err error) string {
	switch {
	case errors.Is(err, errTownMedicine):
		return "请在普通城镇或赛丽亚房间使用该药水，未消耗道具。"
	case errors.Is(err, errSpeedActive):
		return "城镇移速加成还在生效，重复使用不会延长时间，未消耗道具。"
	case errors.Is(err, errRepeatedMedicine):
		return "该次使用已处理，未重复消耗药剂。"
	case errors.Is(err, characters.ErrFatigueFull):
		return "疲劳值已满，未消耗药剂。"
	case errors.Is(err, characters.ErrFatigueDaily):
		return "今天已达到该药剂的使用上限，未消耗药剂。"
	case errors.Is(err, characters.ErrMedicineCooldown):
		return "药剂冷却中，请稍后使用。"
	case errors.Is(err, catalog.ErrUnsupportedMedicine):
		return "此道具暂不支持直接使用，道具已保留。"
	default:
		return "当前无法使用该道具，请检查角色状态及背包。"
	}
}
