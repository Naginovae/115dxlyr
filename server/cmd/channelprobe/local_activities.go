package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// A 56.5.15 activity is enabled only by an explicit binding. In particular the
// older catalog's 510, 801, 878, 2666 and 2719 belong to other events.
type localActivities struct {
	trialMissions567   bool
	v567               bool
	retired567         map[uint32]bool
	passes567          map[uint32]*characters.PassPlan567
	weekendChannels567 map[uint32]bool
	ids                []uint16
	calendar           map[uint16]gamewire.CalendarEntry565
	attendance         *localAttendancePlan
	miracle            *catalog.MiracleNote
	boxes              map[uint32]catalog.Item
}

const localActivitySource = "66f661147650a090bf95deda75d90d207e8eb268f2f045809e74ec85b6c62d7c"

func (a *localActivities) loginList(channel uint32, existing []uint16) ([]uint16, map[uint16]gamewire.CalendarEntry565) {
	if a == nil {
		return existing, nil
	}
	if a.v567 && channel != 22 {
		return a.special567(channel, existing, time.Now()), nil
	}
	switch channel {
	case 8, 137, 13, 138:
		if d, ok := a.calendar[2666]; ok && !slices.Contains(existing, uint16(2666)) {
			return append(slices.Clone(existing), 2666), map[uint16]gamewire.CalendarEntry565{2666: d}
		}
		return existing, nil
	case 22:
	default:
		return existing, nil
	}
	ids := append(slices.Clone(existing), a.ids...)
	slices.Sort(ids)
	return slices.Compact(ids), a.calendar
}

func localActivityCalendar(base, newer *pvf.Archive) (*localActivities, error) {
	if newer == nil || base == nil || newer.Snapshot().Checksum != localActivitySource {
		return nil, fmt.Errorf("expected the 56.5.15 activity catalog")
	}
	raw, err := base.CachedRule("activities-v4")
	if err != nil {
		return nil, err
	}
	type row struct {
		Id             uint16
		Path, Window   string
		Category       byte
		PeriodStartsAt uint32
	}
	var old struct{ Activities []row }
	if err = json.Unmarshal(raw, &old); err != nil {
		return nil, err
	}
	tokens, err := newer.Tokens("list/event.lst")
	if err != nil {
		return nil, err
	}
	rows, err := catalog.ParseIndex(tokens)
	if err != nil {
		return nil, err
	}
	idx := make(map[uint32]string, len(rows))
	for _, r := range rows {
		idx[r.ID] = r.Path
	}
	// Matched by exact file in BOTH exports. A blank title denotes a
	// dependent switch whose entry point is the other activity's calendar.
	same := map[uint16]string{
		313: "畅享时光", 331: "金秋8日丰收之旅", 374: "每周挑战，惊喜不断",
		388: "流浪乐团每日任务", 389: "", 885: "米拉蔻的千海天探索笔记",
		662: "千海天冒险奇迹加速返场", 2966: "艾娜的奇迹加速特训营",
		754: "土罐的清凉夏日宾果！", 877: "", 2788: "神驹保卫战",
		2532: "阿拉德谋略战3", 2662: "星蕴石养成模拟机",
		2833: "英雄之歌：流浪乐团大合奏", 3138: "无限觉醒成员猜猜看",
		129: "选取之王", 371: "塔罗卡增益", 760: "达尔菲的时尚精选",
		802: "破浪者通行券", 807: "夏末绽放的回忆礼盒", 1035: "重泉硬币",
		2698: "女蓝拳使者通行券", 2721: "集合啦！阿拉德游乐会",
		2733: "阿拉德金曲大赏", 2790: "次元能量装置", 2791: "千海天的冒险小惊喜",
		2792: "NBA世界巡回赛", 2906: "迷你角色的太初之旅", 2909: "末日军团排名",
		2941: "宇宙宝物解码中！", 2967: "无限觉醒人生四格", 2968: "NBA全场得分王",
		2969: "巡航于千海之天", 4163: "夏日餐厅",
	}
	out := &localActivities{calendar: make(map[uint16]gamewire.CalendarEntry565)}
	out.miracle, err = catalog.ImportMiracleNote(base)
	if err != nil {
		return nil, err
	}
	// PeriodConnectionKeepingEvent is a fixed common event outside event.lst.
	if _, ok := base.FindFile("event/periodconnectionkeepingevent.evt"); !ok {
		return nil, fmt.Errorf("missing weekly attendance script")
	}
	out.ids = []uint16{387}
	const end = 2019592799   // same long-term end marker as the CN calendar
	const start = 1767196800 // 2026-01-01 UTC+8, for undated entries
	for _, r := range old.Activities {
		title, ok := same[r.Id]
		if !ok {
			continue
		}
		p := strings.ToLower(strings.ReplaceAll(r.Path, "\\", "/"))
		if idx[uint32(r.Id)] != p {
			return nil, fmt.Errorf("activity %d changed path", r.Id)
		}
		out.ids = append(out.ids, r.Id)
		if title != "" && r.Window != "" {
			out.calendar[r.Id] = gamewire.CalendarEntry565{Title: title, Window: r.Window, Category: r.Category, Start: max(r.PeriodStartsAt, start), End: end}
		}
		delete(same, r.Id)
	}
	if len(same) != 0 {
		return nil, fmt.Errorf("missing base activities %v", same)
	}
	// Use only windows actually named by current scripts. With no known
	// window the client selects its own panel from the event id.
	for _, e := range []struct {
		id                  uint16
		path, title, window string
	}{
		{801, "1126_primevalroad_search/specevent.evt", "太初之路：扭曲边界", "higher dungeon challenge event window/0/0"},
		{878, "1126_specialmission/specialmission.evt", "DNFU 嘉年华特别任务", ""},
		{2666, "1126_arena_s9_event/arena_s9_event.evt", "决斗场第9季：荣誉之战", ""},
		{2719, "1126_calabash_attendance/chn_calabashattendance.ctp", "彩莲盛开七色齐！", ""},
		{2942, "1126_calabash_minigame/chn_calabashminigame.ctp", "葫芦兄弟的阿拉德冒险记！", ""},
		{2798, "1126_costdiscount/chn_costdiscountevent.ctp", "", ""},
	} {
		path := "live/event/chn/2026/" + e.path
		if idx[uint32(e.id)] != path {
			return nil, fmt.Errorf("missing or mismatched 56.5.15 activity %d", e.id)
		}
		if strings.HasSuffix(path, ".ctp") {
			t, err := newer.CachedCompiledTable(path)
			if err != nil {
				return nil, err
			}
			if e.id == 2798 && !transformDiscountTable(t) {
				return nil, fmt.Errorf("unexpected cost discount rules")
			}
		} else {
			source, err := catalog.ReadScript(newer, path)
			if err != nil {
				return nil, err
			}
			if e.id == 801 {
				v := catalog.SectionTokens(source, "[popup window string]")
				if len(v) != 1 || v[0].Text+"/0/0" != e.window {
					return nil, fmt.Errorf("unexpected exploration window")
				}
			}
		}
		out.ids = append(out.ids, e.id)
		if e.title != "" {
			out.calendar[e.id] = gamewire.CalendarEntry565{Title: e.title, Window: e.window, Category: 3, Start: start, End: end}
		}
	}
	// The client's 56.5.15 file list includes these entries. No matching server
	// mission table is available, so never reuse the old 510/DPL handlers.
	for id, suffix := range map[uint16]string{510: "1112_sandbag/sandbagspec.evt", 960: "1112_magical_board/magicalboard.evt", 2971: "0922_hellpartyevent/hellpartycrewrecruitment.ctp"} {
		if idx[uint32(id)] == "live/event/chn/2026/"+suffix {
			out.ids = append(out.ids, id)
		}
	}
	slices.Sort(out.ids)
	if _, err := gamewire.CalendarEvents565(out.ids, out.calendar); err != nil {
		return nil, err
	}
	return out, nil
}

func transformDiscountTable(t pvf.CompiledTable) bool {
	var all, rate, items, scope bool
	for _, r := range t.Records {
		v := r.Cells
		switch r.Name {
		case "[job]":
			all = len(v) == 1 && v[0].Text == "all"
		case "[discount rate]":
			rate = len(v) == 1 && math.Abs(v[0].Number-0.3) < 1e-8
		case "[discount item list]":
			items = len(v) == 2 && v[0].Number == 0 && v[1].Number == 10401346
		case "[discount scope]":
			scope = len(v) == 3 && v[0].Text == "equipment transform" && v[1].Text == "primer transform" && v[2].Text == "equipment carving"
		}
	}
	return all && rate && items && scope
}

// Only change the per-piece transformation quote. Stock, soul, unseal,
// crafting and unrelated currencies retain their normal requirements.
func (a *armoryCatalog) transformPrice(c armoryCost) armoryCost {
	if a.eventDiscount && (c.item == 0 || c.item == 10401346) && c.amount != 0 {
		c.amount = max(1, uint32(uint64(c.amount)*70/100))
	}
	return c
}
