package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func (s *activitySession) history567(text string, products map[uint32]catalog.HistoryProduct567, choices *historyChoices567, boosters historyBoosters567, r characters.Role, town bool) (bool, error) {
	fields := strings.Fields(strings.TrimPrefix(text, "/"))
	if !s.v567 || s.role == 0 || s.role != r.ID || len(fields) == 0 || len(products) == 0 {
		return false, nil
	}
	switch fields[0] {
	case "历史礼包", "免费领取":
	default:
		return false, nil
	}
	say := func(msg string) (bool, error) { return true, s.notice567(msg) }
	if !town || s.attendance.plan == nil {
		return say("请在普通频道城镇查看和领取历史道具。")
	}
	if fields[0] == "免费领取" {
		if len(fields) != 2 {
			return say("格式为「免费领取 编号」。可先输入「历史礼包 关键词」查找。")
		}
		code, err := strconv.ParseUint(fields[1], 10, 32)
		product, ok := products[uint32(code)]
		if err != nil || !ok {
			return say("未找到该历史编号。请使用「历史礼包 关键词」查询。")
		}
		if product.Kind == "[booster selection]" && !choices.allowed(product.ItemID, r) {
			return say("该礼盒不适用于当前角色的职业、转职或等级，未领取。")
		}
		if b := boosters[product.ItemID]; b != nil && (int32(r.Level) < b.minLevel || !slices.Contains(b.Jobs, "[all]") && !slices.Contains(b.Jobs, choices.jobs[r.Profession])) {
			return say("该礼盒不适用于当前角色的职业或等级，未领取。")
		}
		row, given, err := s.store.ClaimHistory567(context.Background(), s.role, product)
		if err != nil {
			s.report("history-grant", err)
			return say("未能放入背包，请检查对应栏位的剩余空间。")
		}
		if !given {
			return say("该账号已经领取过这件历史道具。")
		}
		if s.log != nil {
			s.log(map[string]any{"kind": "history_claim", "role": s.role, "item": product.ItemID, "slot": row.Slot, "id": product.CommodityID})
		}
		if err = s.send(0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(row)}, false)); err != nil {
			return true, err
		}
		return say("已免费领取「" + product.Name + "」，请查收背包。")
	}
	if len(fields) < 2 || len(fields) > 3 {
		return say("输入「历史礼包 名称或分类 页码」搜索，例如「历史礼包 光环 1」。输入「免费领取 编号」领到当前角色，每个账号每款一次。")
	}
	page := 1
	if len(fields) == 3 {
		n, err := strconv.Atoi(fields[2])
		if err != nil || n < 1 || n > len(products) {
			return say("页码应为从1开始的整数。")
		}
		page = n
	}
	var hit []uint32
	for id, p := range products {
		if fields[1] == "全部" || strings.Contains(strings.ToLower(p.Category+" "+p.Name+" "+p.ReleaseDate), strings.ToLower(fields[1])) {
			hit = append(hit, id)
		}
	}
	slices.Sort(hit)
	const size = 4
	if len(hit) == 0 {
		return say("未找到该历史道具。可以按时装、宠物、武器装扮、光环、称号、伤害字体查询。")
	}
	pages := (len(hit) + size - 1) / size
	if page > pages {
		return say(fmt.Sprintf("共%d页，请换一个页码。", pages))
	}
	if err := s.notice567(fmt.Sprintf("历史道具 %d/%d 页，使用「免费领取 编号」，每账号每款一次。", page, pages)); err != nil {
		return true, err
	}
	for _, id := range hit[(page-1)*size : min(page*size, len(hit))] {
		if err := s.notice567(fmt.Sprintf("%d  %s", id, products[id].Name)); err != nil {
			return true, err
		}
	}
	return true, nil
}
