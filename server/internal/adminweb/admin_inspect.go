package adminweb

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
)

type inspectedItem struct {
	Space            byte              `json:"space"`
	Slot             uint16            `json:"slot"`
	Template         uint32            `json:"template"`
	Name             string            `json:"name"`
	Kind             string            `json:"kind"`
	Quantity         uint32            `json:"quantity"`
	Stackable        bool              `json:"stackable"`
	Durability       uint16            `json:"durability"`
	Reinforcement    byte              `json:"reinforcement"`
	Forge            byte              `json:"forge"`
	AmplifyType      byte              `json:"amplify_type"`
	AmplifyValue     uint16            `json:"amplify_value"`
	Card             uint32            `json:"card"`
	CardLevel        byte              `json:"card_level"`
	NativeTitlePool  uint16            `json:"native_title_pool,omitempty"`
	NativeTitleIndex byte              `json:"native_title_index,omitempty"`
	NativeOddOptions []nativeOddOption `json:"native_odd_options,omitempty"`
}

type nativeOddOption struct {
	Type  byte `json:"type"`
	Value int8 `json:"value"`
}

func nativeItemAttributes(template uint32, space byte, state []byte) (uint16, byte, []nativeOddOption) {
	if len(state) != 212 {
		return 0, 0, nil
	}
	if space == 47 || template == 400410181 {
		var rows []nativeOddOption
		for i := 0; i < 4; i++ {
			if state[128+i] != 0 {
				rows = append(rows, nativeOddOption{state[128+i], int8(state[132+i])})
			}
		}
		return 0, 0, rows
	}
	if template >= 400330836 && template <= 400330885 {
		return binary.LittleEndian.Uint16(state[97:99]), state[99], nil
	}
	return 0, 0, nil
}

type inspectedQuest struct {
	ID        uint16 `json:"id"`
	Name      string `json:"name"`
	Remaining uint32 `json:"remaining"`
}

type roleInspection struct {
	Role      int64            `json:"role"`
	Items     []inspectedItem  `json:"items"`
	Quests    []inspectedQuest `json:"quests"`
	Completed int              `json:"completed"`
}

func (s *Server) inspect(ctx context.Context, role int64) (any, error) {
	var source string
	if err := s.Index.QueryRowContext(ctx, "SELECT value FROM meta WHERE key='source'").Scan(&source); err != nil {
		return nil, err
	}
	view, err := s.Store.AdminInspect(ctx, role, source)
	if err != nil {
		return nil, err
	}
	out := roleInspection{
		Role: role, Completed: view.Completed,
		Items:  make([]inspectedItem, 0, len(view.Items)),
		Quests: make([]inspectedQuest, 0, len(view.Active)),
	}
	for _, q := range view.Active {
		out.Quests = append(out.Quests, inspectedQuest{q.ID, s.QuestNames[uint32(q.ID)], q.Remaining})
	}
	for _, item := range view.Items {
		row := inspectedItem{
			Space: item.Space, Slot: item.Slot, Template: item.Template,
			Quantity: item.Quantity, Durability: item.Durability, Stackable: item.ID == 0,
		}
		if len(item.State) != 0 {
			meta, err := gamewire.ReadItemStateMetadata(item.State)
			if err != nil || meta.Template != item.Template {
				return nil, fmt.Errorf("装备 %d 的成长记录无效", item.Template)
			}
			row.Reinforcement, row.Forge = meta.Reinforcement, meta.Forge
			row.AmplifyType, row.AmplifyValue = meta.AmplifyType, meta.AmplifyValue
			row.Card, row.CardLevel = meta.Card, meta.CardLevel
			row.NativeTitlePool, row.NativeTitleIndex, row.NativeOddOptions = nativeItemAttributes(item.Template, item.Space, item.State)
		}
		out.Items = append(out.Items, row)
	}
	// Release the save transaction before consulting the read-only item
	// catalog. Unknown IDs are kept so a missing name cannot hide an item.
	for batch := range slices.Chunk(out.Items, 256) {
		if err := s.inspectItemLabels(ctx, batch); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Server) inspectItemLabels(ctx context.Context, items []inspectedItem) error {
	ids := make([]any, len(items))
	for i := range items {
		ids[i] = items[i].Template
	}
	rows, err := s.Index.QueryContext(ctx, "SELECT id,name,kind FROM items WHERE id IN (?"+strings.Repeat(",?", len(items)-1)+")", ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type label struct{ name, kind string }
	labels := make(map[uint32]label, len(items))
	for rows.Next() {
		var id uint32
		var value label
		if err := rows.Scan(&id, &value.name, &value.kind); err != nil {
			return err
		}
		labels[id] = value
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range items {
		value := labels[items[i].Template]
		items[i].Name, items[i].Kind = value.name, value.kind
		if s.Build == "56.7.15.0" && items[i].Name == "" {
			items[i].Name = roadLabels567[items[i].Template]
		}
	}
	return nil
}

// LoadInspectQuests supplies summaries when the archive has a string-table
// reference without a translated quest name. Never present a reference key
// as if it were a localized title.
func LoadInspectQuests(path, hash string) (map[uint32]string, error) {
	quests, err := catalog.LoadQuests(path)
	if err != nil {
		return nil, err
	}
	if quests.Source.Checksum != hash {
		return nil, fmt.Errorf("任务目录和物品目录来源不一致")
	}
	grades := map[string]string{
		"[epic]": "史诗", "[episode]": "外传", "[title]": "称号", "[side]": "支线",
		"[daily]": "每日", "[daily mission]": "每日任务", "[guide]": "引导", "[special]": "特殊",
		"[normaly repeat]": "重复", "[adventure guide]": "冒险引导", "[urgent]": "紧急",
		"[hidden]": "隐藏", "[mission]": "任务", "[wedding]": "婚礼",
	}
	objectives := map[string]string{
		"[meet npc]": "拜访 NPC", "[clear map]": "通关地图", "[seeking]": "收集物品",
		"[condition under clear]": "按条件通关", "[reach the range]": "到达指定区域",
		"[clear quest]": "完成指定任务", "[clear a dungeon]": "通关地下城",
		"[pvp quest]": "决斗场", "[use item]": "使用道具", "[hunt monster]": "击败怪物",
		"[seek n meet npc]": "收集物品并拜访 NPC", "[look cinematic]": "观看剧情",
		"[get score]": "获得指定分数", "[level up]": "提升等级", "[awakening]": "觉醒",
		"[upgrade item]": "强化装备", "[disjoint item]": "分解装备", "[get item]": "获取道具",
	}
	names := make(map[uint32]string, len(quests.Quests))
	for id, q := range quests.Quests {
		if name := catalog.SectionTokens(q.Script, "[name]"); len(name) == 1 && strings.TrimSpace(name[0].Text) != "" {
			names[id] = strings.TrimSpace(name[0].Text)
			continue
		}
		grade, goal := grades[q.Grade], objectives[q.Kind]
		switch {
		case grade != "" && goal != "":
			names[id] = grade + " · " + goal
		case grade != "":
			names[id] = grade
		case goal != "":
			names[id] = goal
		default:
			names[id] = "任务"
		}
	}
	return names, nil
}
