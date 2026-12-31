package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

type armoryCreateRecipe struct {
	stone    bool
	payments map[int32][]armoryCost
}

// Journal "create cost" is indexed by exact item ID. Each item group has
// independent payment choices. A choice can require several simultaneous
// payments, including material 0 (gold).
func armoryCreateRecipes(journal []armorySection, categories map[string][]uint32) (map[uint32]armoryCreateRecipe, error) {
	out := make(map[uint32]armoryCreateRecipe)
	var groups []armorySection
	for _, section := range journal {
		if section.Name != "create cost" {
			continue
		}
		if groups != nil || len(section.Children) == 0 {
			return nil, fmt.Errorf("invalid armory creation table")
		}
		groups = section.Children
	}
	for _, group := range groups {
		var ids []json.RawMessage
		var options []armorySection
		for _, field := range group.Children {
			switch field.Name {
			case "item index":
				if len(ids) > 0 {
					return nil, fmt.Errorf("ambiguous creation item list")
				}
				ids = field.Values
			case "costs":
				if len(options) > 0 {
					return nil, fmt.Errorf("ambiguous creation costs")
				}
				options = field.Children
			}
		}
		if group.Name != "group" || len(ids) == 0 || len(options) == 0 {
			return nil, fmt.Errorf("incomplete creation group")
		}
		payments := make(map[int32][]armoryCost)
		for _, option := range options {
			raw := option.Values
			var method int32
			if option.Name != "cost" || len(raw) < 3 || len(raw)%2 == 0 || json.Unmarshal(raw[0], &method) != nil || method <= 0 || payments[method] != nil {
				return nil, fmt.Errorf("invalid armory payment choice")
			}
			for i := 1; i < len(raw); i += 2 {
				var cost armoryCost
				if string(raw[i]) == "null" || json.Unmarshal(raw[i], &cost.item) != nil || json.Unmarshal(raw[i+1], &cost.amount) != nil ||
					cost.item > math.MaxInt32 || cost.amount == 0 || cost.amount > math.MaxInt32 {
					return nil, fmt.Errorf("invalid armory creation payment")
				}
				payments[method] = append(payments[method], cost)
			}
		}
		for _, raw := range ids {
			var id uint32
			if json.Unmarshal(raw, &id) != nil || id == 0 || id > math.MaxInt32 || out[id].payments != nil ||
				!slices.Contains(categories["peculiar group"], id) && !slices.Contains(categories["new peculiar group"], id) {
				return nil, fmt.Errorf("invalid armory creation item %d", id)
			}
			out[id] = armoryCreateRecipe{stone: slices.Contains(categories["amalgamation group"], id), payments: payments}
		}
	}
	return out, nil
}

// C2266 uses the target body slot even for a fusion stone. Its equipment
// type is generic, so require a single explicit part in the item script.
func armoryCreateSlot(eq catalog.Item, stone bool) uint16 {
	if eq.Stackable || eq.MinimumLevel != 115 || stone != (eq.Kind == "[amalgamation stone]") {
		return 0
	}
	if !stone {
		return characters.BodySlots[eq.Kind]
	}
	var slot uint16
	for i, tok := range eq.Source.Cells {
		if tok.Type != 3 || tok.Text != "[amalgamation part]" {
			continue
		}
		if slot != 0 || i+1 >= len(eq.Source.Cells) {
			return 0
		}
		part := eq.Source.Cells[i+1]
		if part.Type != 6 || characters.BodySlots[part.Text] == 0 {
			return 0
		}
		slot = characters.BodySlots[part.Text]
	}
	return slot
}

func (a *armoryCatalog) planCreation(req gamewire.ArmoryRequest, stock map[uint32]uint32) (characters.ArmoryChange, error) {
	var plan characters.ArmoryChange
	due := map[uint32]uint32{}
	for _, choice := range req.Choices {
		id := choice.Target
		recipe := a.creation[id]
		costs := recipe.payments[req.MaterialGroup]
		if len(costs) == 0 || a.baseSet[id] != 0 {
			return characters.ArmoryChange{}, fmt.Errorf("装备库没有该制作配方或支付方式")
		}
		eq, ok := a.equipment.Item(id)
		if !ok || armoryCreateSlot(eq, recipe.stone) != choice.BodySlot {
			return characters.ArmoryChange{}, fmt.Errorf("制作装备与所选部位不符")
		}
		if stock[id] == 0 {
			return characters.ArmoryChange{}, fmt.Errorf("装备库缺少目标装备 %d", id)
		}
		for _, cost := range costs {
			if cost.amount > math.MaxUint32-due[cost.item] {
				return characters.ArmoryChange{}, fmt.Errorf("armory creation amount overflow")
			}
			due[cost.item] += cost.amount
		}
		plan.Creations = append(plan.Creations, characters.ArmoryCreation{Template: id, Durability: eq.Durability})
	}
	plan.Gold = due[0]
	delete(due, 0)
	for _, id := range slices.Sorted(maps.Keys(due)) {
		plan.Materials = append(plan.Materials, characters.DungeonEntryCost{Amount: due[id], Alternatives: []characters.DungeonEntryMaterial{{Template: id}}})
	}
	return plan, nil
}

func (a *armoryCatalog) createEquipment(store *characters.Store, role characters.Role, key string, body []byte, ready bool) ([]byte, error) {
	req, err := gamewire.ParseArmoryCreate(body)
	if err != nil {
		return gamewire.ArmoryCreateResult(false), err
	}
	if a == nil || store == nil || !ready || role.Level < 115 || len(a.creation) == 0 {
		return gamewire.ArmoryCreateResult(false), fmt.Errorf("armory unavailable")
	}
	err = store.ChangeArmoryOnce(context.Background(), role.ID, key, body, a.initial, a.baseSet, func(_ []characters.Item, stock map[uint32]uint32, _ uint32) (characters.ArmoryChange, error) {
		return a.planCreation(req, stock)
	})
	return gamewire.ArmoryCreateResult(err == nil), err
}

func armoryCreateNotice(err error) string {
	var missing *characters.DungeonEntryDenied
	switch {
	case errors.Is(err, characters.ErrArmoryCreateBagFull):
		return "装备栏空间不足，请先整理背包。"
	case errors.As(err, &missing):
		return strings.Replace(missing.Message, "入场材料不足", "装备制作材料不足", 1)
	case strings.HasPrefix(err.Error(), "装备变换金币不足"):
		return "装备制作金币不足。"
	case strings.HasPrefix(err.Error(), "装备库缺少目标装备"), err.Error() == "装备库没有该制作配方或支付方式", err.Error() == "制作装备与所选部位不符":
		return err.Error() + "。"
	case err.Error() == "armory unavailable":
		return "请使用115级角色在城镇中操作装备库。"
	default:
		return "无法完成装备制作，请检查所选部位、装备库库存和材料。"
	}
}
