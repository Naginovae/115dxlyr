package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

// 885 and 389 share one board. Each crossing on the first script adds
// research power to the second. A hurdle has a reward but gives no power.
type MiracleNote struct {
	Tasks       [20][]MiracleStep
	Discoveries [10][]MiracleStep
	Hurdles     []MiracleStep
	Items       map[uint32]Item
	DailyGoals  [4]int
}

type MiracleStep struct {
	Goal, Points int
	Item, Count  uint32
}

func ImportMiracleNote(base *pvf.Archive) (*MiracleNote, error) {
	const root = "live/event/chn/2026/0423_miraclethousandseasnote/"
	if base == nil {
		return nil, fmt.Errorf("missing miracle note archive")
	}
	events, err := roadScripts(base, "event", map[uint32]string{885: root + "miraclemissionguidedailyweekly.evt", 389: root + "miraclemissionaccumachieve.cos"})
	if err != nil {
		return nil, err
	}
	n := &MiracleNote{Items: make(map[uint32]Item)}
	if err = n.loadTasks(events[885].Cells); err != nil {
		return nil, err
	}
	if err = n.loadDiscoveries(events[389].Cells); err != nil {
		return nil, err
	}
	daily, err := base.Tokens("contents/2022/110levelextensionsystem/mainmissionsystem/etc/dailymissionsystem.etc")
	if err != nil {
		return nil, err
	}
	if err = n.loadDaily(daily); err != nil {
		return nil, err
	}
	cells, err := base.Tokens("list/stackable.lst")
	if err != nil {
		return nil, err
	}
	paths, err := IndexedPaths(cells)
	if err != nil {
		return nil, err
	}
	for id := range n.Items {
		source, err := ResolveScript(base, paths[id])
		if err != nil {
			return nil, err
		}
		item, reason := parseGroundStackable(id, source)
		if reason != "" || !item.Stackable {
			return nil, fmt.Errorf("missing miracle reward %d: %s", id, reason)
		}
		n.Items[id] = item
	}
	return n, nil
}

// BindBoxes routes fixed-content rewards through the local town box handler.
// Selection boxes must retain the player's choice and their own handler.
func (n *MiracleNote) BindBoxes(boxes map[uint32]Item) error {
	if n == nil || boxes == nil {
		return fmt.Errorf("missing miracle box catalog")
	}
	for id, def := range n.Items {
		if def.Kind != "[booster]" {
			continue
		}
		def.MinimumLevel = firstQuestInt(def.Source.Cells, "[minimum level]", 0)
		switch id {
		case 490041637:
			if !roadInts(section(def.Source.Cells, "[equipment]"), 1, 400330860, 1000, 1) {
				return fmt.Errorf("invalid miracle title reward")
			}
			boxes[id] = def
			continue
		case 490041705, 490041970:
			// The weekly limit applies at purchase, not use. Preserve the
			// original item for all other consumers of this source.
			limit := section(def.Source.Cells, "[purchase limit]")
			want := map[uint32]int32{490041705: 2, 490041970: 3}
			if len(limit) != 3 || limit[0].Text != "account" || limit[1].Text != "weekly" || !roadInts(limit[2:], want[id]) {
				return fmt.Errorf("unexpected purchase cap on %d", id)
			}
			// 15 is an ordinary [etc] item in stackable.lst, not one of the
			// premiumlist contracts handled by the shop's [cera] branch.
			if id == 490041705 && !roadInts(section(def.Source.Cells, "[cera]"), 1, 15, 1000, 2) {
				return fmt.Errorf("invalid miracle cash item")
			}
			var cells []pvf.Token
			for i := 0; i < len(def.Source.Cells); i++ {
				t := def.Source.Cells[i]
				if t.Type == 3 && t.Text == "[purchase limit]" {
					if i+4 >= len(def.Source.Cells) || def.Source.Cells[i+4].Text != "[/purchase limit]" {
						return fmt.Errorf("incomplete purchase limit %d", id)
					}
					i += 4
					continue
				}
				if id == 490041705 && t.Type == 3 {
					switch t.Text {
					case "[cera]":
						t.Text = "[etc]"
					case "[/cera]":
						t.Text = "[/etc]"
					}
				}
				cells = append(cells, t)
			}
			def.Source.Cells = cells
		}
		if _, err := ActivityBoosterGroups(def.Source); err != nil {
			return fmt.Errorf("miracle box %d: %w", id, err)
		}
		boxes[id] = def
	}
	return nil
}

// Use four verifiable Base goals from different categories as local
// objectives. This grants progress on 885, not the separate board's payouts.
func (n *MiracleNote) loadDaily(ts []pvf.Token) error {
	rows, err := textBlocks(ts, "mission")
	if err != nil {
		return err
	}
	for i, want := range [...]struct {
		id     int32
		action string
		filter []int32
	}{
		{175, "proper dungeon", []int32{-1, -1}},
		{500, "use fatigue", nil},
		{1400, "kill proper monster", []int32{0, -1}},
		{700, "disjoint equip", nil},
	} {
		for _, row := range rows {
			if !roadInts(section(row, "[index]"), want.id) {
				continue
			}
			condition, level := section(row, "[clear condition]"), section(row, "[level]")
			if len(level) != 2 || level[0].Text != ">=" || !roadInts(level[1:], 100) ||
				len(condition) != len(want.filter)+2 || condition[0].Text != want.action ||
				!roadInts(condition[1:len(condition)-1], want.filter...) {
				return fmt.Errorf("invalid miracle daily objective %d", want.id)
			}
			goal := condition[len(condition)-1]
			if goal.Type == 0 && goal.Value > 0 {
				n.DailyGoals[i] = int(goal.Value)
			}
			break
		}
		if n.DailyGoals[i] == 0 {
			return fmt.Errorf("missing miracle daily objective %d", want.id)
		}
	}
	return nil
}

func (n *MiracleNote) loadTasks(ts []pvf.Token) error {
	rows, err := textBlocks(ts, "mission")
	if err != nil || len(rows) != len(n.Tasks) || !roadInts(section(ts, "[hud check other event]"), 389) {
		return fmt.Errorf("invalid mission board 885")
	}
	actions := [...]string{"play guide", "play guide", "play guide", "play guide", "play guide", "clear malefic dungeon", "clear endkeeper of order", "df mission", "clear jooncheon higher dungeon", "clear legion or raid", "connect", "clear proper dungeon", "daily df mission", "clear daily mission", "connect", "clear endkeeper of order", "clear jooncheon higher dungeon", "weekly df mission", "clear legion or raid", "clear weekly mission"}
	for i, row := range rows {
		period := "none"
		if i >= 14 {
			period = "weekly"
		} else if i >= 10 {
			period = "daily"
		}
		reset := section(row, "[reset]")
		if !roadInts(section(row, "[index]"), int32(i)) || len(reset) != 1 || reset[0].Text != period ||
			i == 5 && !roadInts(section(row, "[daily max count]"), 4) ||
			(i == 8 || i == 9) && !roadInts(section(row, "[weekly max count]"), 15) ||
			(i == 10 || i == 14) && !roadInts(section(row, "[daily max count]"), 1) ||
			i == 13 && !roadInts(section(row, "[clear param]"), 10, -1, 11, -1, 12, -1) ||
			i == 19 && !roadInts(section(row, "[clear param]"), 14, -1, 15, -1, 16, -1, 17, -1, 18, -1) {
			return fmt.Errorf("invalid mission 885/%d", i)
		}
		steps, err := textBlocks(row, "step")
		if err != nil {
			return err
		}
		if i >= 5 && i < 10 {
			if len(steps) != 8 || !roadInts(section(row, "[prior mission index]"), int32(i-5)) {
				return fmt.Errorf("invalid guide dependency %d", i)
			}
		} else if len(steps) == 0 {
			steps = [][]pvf.Token{row}
		} else {
			return fmt.Errorf("unexpected mission levels %d", i)
		}
		previous := 0
		for j, step := range steps {
			action := section(step, "[clear condition]")
			points := section(step, "[addtional event value]")
			gift := section(step, "[reward]")
			if len(steps) > 1 && !roadInts(section(step, "[order]"), int32(j)) ||
				len(action) != 2 || action[0].Text != actions[i] || action[1].Type != 0 || int(action[1].Value) <= previous ||
				len(points) != 3 || !roadInts(points, 389, points[1].Value, 0) || points[1].Value < 1 ||
				len(gift) != 2 || gift[0].Type != 0 || gift[1].Type != 0 || gift[0].Value < 1 || gift[1].Value < 1 {
				return fmt.Errorf("invalid 885 progress %d/%d", i, j)
			}
			s := MiracleStep{int(action[1].Value), int(points[1].Value), uint32(gift[0].Value), uint32(gift[1].Value)}
			n.Tasks[i] = append(n.Tasks[i], s)
			n.Items[s.Item] = Item{}
			previous = s.Goal
		}
	}
	return nil
}

func (n *MiracleNote) loadDiscoveries(ts []pvf.Token) error {
	hurdles, err := textBlocks(ts, "hurdle")
	if err != nil || len(hurdles) != 9 || !roadInts(section(ts, "[level limit]"), 1) || !roadInts(section(ts, "[equipment rarity point table]"), 2, 1, 3, 2, 6, 4, 4, 8, 8, 16) {
		return fmt.Errorf("invalid miracle note milestones")
	}
	last := 0
	for _, r := range hurdles {
		v, err := textBlockInts(r)
		if err != nil || len(v) != 9 {
			return fmt.Errorf("invalid miracle note milestone list")
		}
		for j := 0; j < len(v); j += 3 {
			if int(v[j]) <= last || v[j+1] <= 0 || v[j+2] <= 0 {
				return fmt.Errorf("invalid miracle note milestone %d", v[j])
			}
			s := MiracleStep{Goal: int(v[j]), Item: uint32(v[j+1]), Count: uint32(v[j+2])}
			n.Hurdles = append(n.Hurdles, s)
			n.Items[s.Item] = Item{}
			last = s.Goal
		}
	}
	rows, err := textBlocks(ts, "mission")
	if err != nil || len(rows) != len(n.Discoveries) {
		return fmt.Errorf("invalid achievements 389")
	}
	actions := [...]string{"connect", "kill proper monster", "clear proper dungeon", "play time", "disjoint equip", "get equipment not oath and primer", "get equipment oath or primer", "joong cheon higher dungeon clear", "legion clear", "raid clear"}
	targets := [10][]int32{4: {115}, 5: {100005014}, 6: {100005014}, 7: {24, 25, 26, 31, 35, 36}, 8: {106, 107}, 9: {12, 13, 14}}
	for i, row := range rows {
		action := section(row, "[type]")
		limit := [10]int32{7: 30, 8: 15, 9: 15}[i]
		if !roadInts(section(row, "[index]"), int32(i)) || len(action) != 1 || !strings.EqualFold(action[0].Text, actions[i]) ||
			!roadInts(section(row, "[condition index list]"), targets[i]...) || i != 4 && !roadInts(section(row, "[weekly limit]"), limit) {
			return fmt.Errorf("invalid 389 target %d", i)
		}
		steps, err := textBlocks(row, "step")
		if err != nil || len(steps) != 9 {
			return fmt.Errorf("invalid 389 steps %d", i)
		}
		previous := 0
		for _, step := range steps {
			goal, point := section(step, "[goal]"), section(step, "[point]")
			if len(goal) != 1 || goal[0].Type != 0 || int(goal[0].Value) <= previous || len(point) != 1 || point[0].Type != 0 || point[0].Value < 1 || !roadInts(section(step, "[reward]"), 0, 0) {
				return fmt.Errorf("invalid 389 threshold %d", i)
			}
			previous = int(goal[0].Value)
			n.Discoveries[i] = append(n.Discoveries[i], MiracleStep{Goal: previous, Points: int(point[0].Value)})
		}
	}
	return nil
}
