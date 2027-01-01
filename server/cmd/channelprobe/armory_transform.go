package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

type armoryRecipe struct {
	rarity uint32
	group  int32
}
type armoryCost struct{ item, amount uint32 }

// Keep internal catalog and database errors out of player notices.
func armoryNotice(err error) string {
	var missing *characters.DungeonEntryDenied
	if errors.As(err, &missing) {
		return strings.Replace(missing.Message, "入场材料不足", "装备变换材料不足", 1)
	}
	message := err.Error()
	switch {
	case strings.HasPrefix(message, "装备变换金币不足"):
		return "装备变换金币不足。"
	case strings.HasPrefix(message, "启封"), strings.HasPrefix(message, "首次启封"), strings.HasPrefix(message, "圣遗物防具"), strings.HasPrefix(message, "装备库缺少目标装备"):
		return message + "。"
	case message == "protected armory source":
		return "装备处于保护状态，请检查锁定和封印。"
	case message == "armory unavailable":
		return "请使用115级角色在城镇中操作装备库。"
	default:
		return "无法完成装备变换，请检查装备库库存、装备品级和部位。"
	}
}

// A same-rarity conversion keeps the existing soul. Accept only the known
// pair of payment and shared soul from the PVF "need materials" table.
func armoryCosts(rules []armorySection) map[armoryRecipe]armoryCost {
	result := make(map[armoryRecipe]armoryCost)
	rarities := map[string]uint32{"rare": 2, "unique": 3, "legendary": 6, "epic": 4, "primeval": 8}
	for _, r := range rules {
		if r.Name != "need materials" {
			continue
		}
		for _, info := range r.Children {
			var level uint32
			var quality string
			var costs []armorySection
			for _, f := range info.Children {
				if f.Name == "condition" && len(f.Values) == 2 {
					if json.Unmarshal(f.Values[0], &level) != nil || json.Unmarshal(f.Values[1], &quality) != nil {
						break
					}
				}
				if f.Name == "cost" {
					costs = f.Children
				}
			}
			if level != 115 || rarities[quality] == 0 {
				continue
			}
			for _, g := range costs {
				if g.Name != "group" || len(g.Values) != 5 {
					continue
				}
				var v [5]uint32
				valid := true
				for i, raw := range g.Values {
					if json.Unmarshal(raw, &v[i]) != nil {
						valid = false
						break
					}
				}
				if !valid || v[0] == 0 || v[0] > math.MaxInt32 || v[2] == 0 || v[2] > math.MaxInt32/14 || v[3] < 10361512 || v[3] > 10361516 || v[4] != 1 {
					continue
				}
				result[armoryRecipe{rarities[quality], int32(v[0])}] = armoryCost{v[1], v[2]}
			}
		}
	}
	return result
}

func armoryValue(eq catalog.Item, tag string) uint32 {
	cells := eq.Source.Cells
	for i, t := range cells {
		if t.Type == 3 && t.Text == tag && i+1 < len(cells) && cells[i+1].Type == 0 && cells[i+1].Value > 0 {
			return uint32(cells[i+1].Value)
		}
	}
	return 0
}

func (a *armoryCatalog) fitted(template uint32, slot uint16) (catalog.Item, bool) {
	eq, ok := a.equipment.Item(template)
	return eq, ok && eq.MinimumLevel == 115 && checkEquipmentSlotFit(eq, true, 0, slot) == nil
}

// A full suit of equipped base relics can synchronize an active designation.
// Ascended armor has the same stage but must never trigger that update.
func (a *armoryCatalog) wornBaseSet(items []characters.Item) uint32 {
	var set uint32
	var count int
	for _, it := range items {
		if it.Space != 3 || it.Slot < 14 || it.Slot > 18 {
			continue
		}
		target := a.baseSet[it.Template]
		if target == 0 || set != 0 && set != target {
			return 0
		}
		if _, ok := a.fitted(it.Template, it.Slot); !ok {
			return 0
		}
		set = target
		count++
	}
	if count != 5 {
		return 0
	}
	return set
}

func (a *armoryCatalog) canUnseal(worn map[uint16]characters.Item, current, target uint32) (uint32, error) {
	var set uint32
	var base bool
	for _, slot := range []uint16{14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 25} {
		it := worn[slot]
		eq, ok := a.fitted(it.Template, slot)
		if !ok {
			return 0, fmt.Errorf("启封所需的115级装备不齐，槽位 %d", slot)
		}
		rarity := armoryValue(eq, "[rarity]")
		switch {
		case slot <= 18:
			id := armoryValue(eq, "[part set index]")
			isBase := a.baseSet[it.Template] != 0
			if slot == 14 {
				set, base = id, isBase
			}
			if !a.holy[it.Template] || set < 16201 || set > 16212 || id != set || isBase != base || current == 0 && isBase {
				return 0, fmt.Errorf("启封需要五件同套启圣防具")
			}
		case slot <= 21:
			if rarity != 8 {
				return 0, fmt.Errorf("启封需要三件太初首饰")
			}
		default:
			if rarity != 4 && rarity != 8 {
				return 0, fmt.Errorf("启封需要三件史诗及以上特殊装备")
			}
		}
	}
	if target == 0 {
		target = current
	}
	if target == 0 {
		target = set
	}
	if target < 16201 || target > 16212 || current == 0 && target != set {
		return 0, fmt.Errorf("首次启封需要与启圣防具同套")
	}
	return target, nil
}

func (a *armoryCatalog) changeEquipment(store *characters.Store, role characters.Role, op uint16, key string, body []byte, ready bool) ([]byte, error) {
	var req gamewire.ArmoryRequest
	var target uint32
	var err error
	switch op {
	case 2474:
		target, err = gamewire.ParseHolySet(body)
	case 2260:
		req, err = gamewire.ParseArmoryTransform(body)
		if err != nil {
			if set, ok := parseHolySetOnly567(body); ok {
				target = set
				err = nil
				req.Window = set
				req.Count = 1
				req.MaterialGroup = -1
			}
		}
	default:
		err = fmt.Errorf("unknown armory command")
	}
	if err != nil {
		return req.Result(false), err
	}
	if a == nil || store == nil || !ready || role.Level < 115 || len(a.baseSet) != 132 {
		return req.Result(false), fmt.Errorf("armory unavailable")
	}
	err = store.ChangeArmoryOnce(context.Background(), role.ID, key, body, a.initial, a.baseSet, func(items []characters.Item, stock map[uint32]uint32, current uint32) (characters.ArmoryChange, error) {
		worn := make(map[uint16]characters.Item)
		bag := make(map[uint16]characters.Item)
		for _, it := range items {
			if it.Space == 3 {
				worn[it.Slot] = it
			} else if it.Space == 0 {
				bag[it.Slot] = it
			}
		}
		var change characters.ArmoryChange
		if op == 2474 {
			set, err := a.canUnseal(worn, current, target)
			if err != nil {
				return change, err
			}
			change.HolySet = set
			if current == 0 {
				return a.planFirstHolyPhysical567(worn, set)
			}
			return change, nil
		}
		if target != 0 && op == 2260 && len(req.Choices) == 0 {
			if current == 0 {
				return change, fmt.Errorf("圣遗物未首次启封")
			}
			targets := map[uint16]uint32{}
			for id, set := range a.baseSet {
				if set == target {
					def, ok := a.equipment.Item(id)
					if !ok {
						return change, fmt.Errorf("invalid holy set target")
					}
					targets[characters.BodySlots[def.Kind]] = id
				}
			}
			for _, slot := range []uint16{14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 25} {
				it := worn[slot]
				if slot > 18 && !a.ordinary[it.Template] && a.baseSet[it.Template] == 0 {
					continue
				}
				req.Choices = append(req.Choices, gamewire.ArmoryChoice{BodySlot: slot, Space: 3, Slot: slot, Target: targets[slot]})
			}
		}
		return a.planTransform(req, worn, bag, stock, current)
	})
	return req.Result(err == nil), err
}

// Ascended armor first consumes an owned, same-slot epic of the requested
// set. Never debit a permanent relic, nor promote an empty registration.
func (a *armoryCatalog) armorStock(target catalog.Item, stock map[uint32]uint32) uint32 {
	id := target.ID
	set := armoryValue(target, "[part set index]")
	if !a.holy[id] || set == 0 {
		return id
	}
	var result uint32
	for candidate, count := range stock {
		if count == 0 || a.holy[candidate] || result != 0 && result < candidate {
			continue
		}
		eq, ok := a.equipment.Item(candidate)
		if ok && eq.Kind == target.Kind && eq.MinimumLevel == 115 && armoryValue(eq, "[rarity]") == 4 && armoryValue(eq, "[part set index]") == set {
			result = candidate
		}
	}
	if result != 0 {
		return result
	}
	return id
}

func (a *armoryCatalog) planTransform(req gamewire.ArmoryRequest, worn, bag map[uint16]characters.Item, stock map[uint32]uint32, current uint32) (characters.ArmoryChange, error) {
	var change characters.ArmoryChange
	// Reject unsupported branches before charging anything. A partial free
	// conversion can strand a character wearing a mixture of two holy sets.
	holy := a.baseSet[req.Choices[0].Target]
	if holy != 0 {
		if _, err := a.canUnseal(worn, current, holy); err != nil {
			return change, err
		}
		change.HolySet = holy
		var armorChoices int
		for _, c := range req.Choices {
			if c.BodySlot >= 14 && c.BodySlot <= 18 {
				armorChoices++
			}
		}
		if armorChoices > 0 && armorChoices != 5 {
			return change, fmt.Errorf("partial holy armor selection")
		}
	}
	var armor [5]uint32
	for i := range armor {
		armor[i] = worn[uint16(14+i)].Template
	}
	for _, c := range req.Choices {
		if a.baseSet[c.Target] != holy || c.BodySlot < 14 || holy == 0 && c.BodySlot > 18 {
			return change, fmt.Errorf("unsupported or mixed armory selection")
		}
		var it characters.Item
		switch {
		case c.Space == 3 && c.Slot == c.BodySlot:
			it = worn[c.Slot]
		case holy == 0 && c.Space == 0 && c.Slot >= 9:
			it = bag[c.Slot]
		default:
			return change, fmt.Errorf("invalid equipment location")
		}
		if holy != 0 && c.BodySlot > 18 && !a.ordinary[it.Template] && a.baseSet[it.Template] == 0 {
			return change, fmt.Errorf("protected enhanced or sole equipment")
		}
		old, ok := a.fitted(it.Template, c.BodySlot)
		next, valid := a.fitted(c.Target, c.BodySlot)
		if !ok || !valid || it.ID <= 0 {
			return change, fmt.Errorf("invalid armory template at %d", c.BodySlot)
		}
		if b := it.State; len(b) > 0 && (len(b) != 212 || binary.LittleEndian.Uint32(b[2:]) != it.Template || b[13] != 0 || b[96] != 0 || b[109] != 0 || b[10]&0xe0 != 0) {
			return change, fmt.Errorf("protected armory source")
		}
		if it.Template == c.Target {
			continue
		}
		for _, t := range old.Source.Cells {
			if strings.Contains(t.Text, "equipment transform") {
				return change, fmt.Errorf("transform forbidden by source script")
			}
		}
		rarity := armoryValue(next, "[rarity]")
		if rarity == 0 || rarity != armoryValue(old, "[rarity]") {
			return change, fmt.Errorf("cross-rarity transformation unavailable")
		}
		debit := c.Target
		if holy == 0 {
			if a.baseSet[it.Template] != 0 || a.holy[it.Template] != a.holy[c.Target] {
				return change, fmt.Errorf("invalid armor stage change")
			}
			debit = a.armorStock(next, stock)
			if stock[debit] == 0 {
				return change, fmt.Errorf("装备库缺少目标装备 %d", debit)
			}
			cost, ok := a.costs[armoryRecipe{rarity, req.MaterialGroup}]
			if !ok {
				return change, fmt.Errorf("missing armory recipe")
			}
			cost = a.transformPrice(cost)
			if cost.item == 0 {
				change.Gold += cost.amount
			} else {
				change.Materials = append(change.Materials, characters.DungeonEntryCost{Amount: cost.amount, Alternatives: []characters.DungeonEntryMaterial{{Template: cost.item}}})
			}
		} else if c.BodySlot <= 18 {
			armor[c.BodySlot-14] = c.Target
		}
		maximum, err := a.limit(old)
		if err != nil {
			return change, err
		}
		state := gamewire.InventoryStateRecord(it)
		binary.LittleEndian.PutUint32(state[2:], c.Target)
		// Armory origin bans tradable souls. Preserve the source's separate
		// journal-only restriction (0x10) without imposing it on normal gear.
		state[123] |= 0x80
		change.Replacements = append(change.Replacements, characters.ArmoryReplacement{Source: it, Target: c.Target, Stock: debit, Maximum: maximum, State: state})
	}
	if holy != 0 {
		for _, id := range armor {
			if a.baseSet[id] != holy {
				return change, fmt.Errorf("圣遗物防具必须整套切换")
			}
		}
	}
	return change, nil
}

// First C2474 must also convert the qualifying equipment itself. Existing
// V7 relic journal floors are maintained by the same native transaction.
// Black-fang and sole pieces are never downgraded or credited as ordinary.
func (a *armoryCatalog) planFirstHolyPhysical567(worn map[uint16]characters.Item, set uint32) (characters.ArmoryChange, error) {
	change := characters.ArmoryChange{HolySet: set, FirstHolyPhysical: true}
	targets := map[uint16]uint32{}
	for id, s := range a.baseSet {
		if s != set {
			continue
		}
		eq, ok := a.equipment.Item(id)
		slot := characters.BodySlots[eq.Kind]
		if !ok || slot < 14 || targets[slot] != 0 {
			return characters.ArmoryChange{}, fmt.Errorf("invalid first holy mapping")
		}
		targets[slot] = id
	}
	if len(targets) != 11 {
		return characters.ArmoryChange{}, fmt.Errorf("incomplete first holy mapping")
	}
	for _, slot := range []uint16{14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 25} {
		it := worn[slot]
		if slot > 18 && !a.ordinary[it.Template] {
			continue
		}
		target := targets[slot]
		old, ok := a.fitted(it.Template, slot)
		next, valid := a.fitted(target, slot)
		if !ok || !valid || it.ID <= 0 || target == it.Template || armoryValue(old, "[rarity]") != armoryValue(next, "[rarity]") {
			return characters.ArmoryChange{}, fmt.Errorf("invalid first holy source/rarity")
		}
		raw := it.State
		if len(raw) > 0 && (len(raw) != 212 || binary.LittleEndian.Uint32(raw[2:]) != it.Template || raw[13] != 0 || raw[96] != 0 || raw[109] != 0 || raw[10]&0xe0 != 0) {
			return characters.ArmoryChange{}, fmt.Errorf("protected armory source")
		}
		for _, tok := range old.Source.Cells {
			if strings.Contains(tok.Text, "equipment transform") {
				return characters.ArmoryChange{}, fmt.Errorf("transform forbidden by source script")
			}
		}
		state := gamewire.InventoryStateRecord(it)
		if len(raw) == 212 {
			copy(state[:], raw)
			binary.LittleEndian.PutUint16(state[:], it.Slot)
		}
		binary.LittleEndian.PutUint32(state[2:], target)
		state[123] |= 0x80
		change.Replacements = append(change.Replacements, characters.ArmoryReplacement{Source: it, Target: target, Stock: target, State: state})
	}
	if len(change.Replacements) < 5 {
		return characters.ArmoryChange{}, fmt.Errorf("missing first holy armor")
	}
	return change, nil
}

// Exact older C2260 set-only selection has sentinel choices and a single
// nonzero designation; do not accept arbitrary empty or paid requests.
func parseHolySetOnly567(b []byte) (uint32, bool) {
	if len(b) != 120 || binary.LittleEndian.Uint32(b[1:]) != ^uint32(0) || b[103] != 0 || binary.LittleEndian.Uint32(b[104:]) != 1 || b[108] != 0 {
		return 0, false
	}
	for i := 5; i < 103; i += 7 {
		if b[i] != 50 || binary.LittleEndian.Uint16(b[i+1:]) != 0 || binary.LittleEndian.Uint32(b[i+3:]) != ^uint32(0) {
			return 0, false
		}
	}
	set := binary.LittleEndian.Uint32(b[109:])
	if set < 16201 || set > 16212 {
		return 0, false
	}
	return set, true
}
