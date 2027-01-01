package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"slices"
)

const TotalWarDungeon567 = 100003219
const BorderlineDungeon567 = 100003694

type LegacyRoute567 struct {
	Source                                                             string
	Channel, Town, UnlockQuest, JoinQuest, Event, Dungeon, MinLevel    uint32
	Recruiting, Waiting                                                [4]uint32
	Fame                                                               []uint32
	Fatigue, WeeklyEntries, WeeklyRewards, ResetDay, Seconds, Capacity uint32
	Rooms                                                              map[uint32]Room
	Grid                                                               map[[2]byte]uint32
	Start, Result                                                      uint32
	// Only these source map kills, not nominal boss flags, constitute victory.
	FinalTargets map[uint32]uint32
	// Boundary permutations include authored normal rooms before each named.
	Routes      [][]uint32
	Memory      map[uint32][3]uint32
	RewardRoots []LegacyRewardRoot567
}
type LegacyRewardRoot567 struct {
	Recipe, Kind, Difficulty, Subselector, Weight, Flag, Count uint32
	Condition                                                  *uint32
}

func LoadLegacy83_95Rules567(a *pvf.Archive) (map[uint32]*LegacyRoute567, error) {
	if a == nil || a.Snapshot().Checksum != LateQuestResourceSource {
		return nil, fmt.Errorf("current original legacy content source required")
	}
	ds, e := roadScripts(a, "dungeon", map[uint32]string{TotalWarDungeon567: "contents/2022/machinerevolution/dungeon/machinerevolution.dgn", BorderlineDungeon567: "contents/2024/theborderline/dungeon/theborderline.dgn"})
	if e != nil {
		return nil, e
	}
	maps, e := ordinaryIndexedPaths(a, "list/map.lst")
	if e != nil {
		return nil, e
	}
	fame, e := ReadScript(a, "etc/dungeonetc/antievilinfo.etc")
	if e != nil {
		return nil, e
	}
	fg, e := textBlocks(fame.Cells, "specific info")
	if e != nil {
		return nil, e
	}
	reset, e := ReadScript(a, "etc/dungeonetc/dungeonincountinfo.etc")
	if e != nil {
		return nil, e
	}
	resetdays, e := textBlockInts(section(reset.Cells, "[special weekly reset day]"))
	if e != nil || len(resetdays)%2 != 0 {
		return nil, fmt.Errorf("weekly reset source")
	}
	rewards, e := ReadScript(a, "etc/dungeonspecialreward.etc")
	if e != nil {
		return nil, e
	}
	blocks, e := textSingleBlock(rewards.Cells, "dungeon special reward add")
	if e != nil {
		return nil, e
	}
	rewardblocks, e := textBlocks(blocks, "dungeon")
	if e != nil {
		return nil, e
	}
	stackIndex, e := ordinaryIndexedPaths(a, "list/stackable.lst")
	if e != nil {
		return nil, e
	}
	out := map[uint32]*LegacyRoute567{}
	for _, id := range []uint32{TotalWarDungeon567, BorderlineDungeon567} {
		d := ds[id]
		var path, kind, weekly, weeklyReward string
		x := &LegacyRoute567{Source: a.Snapshot().Checksum, Dungeon: id, Rooms: map[uint32]Room{}, Grid: map[[2]byte]uint32{}, FinalTargets: map[uint32]uint32{}, Memory: map[uint32][3]uint32{}, ResetDay: 4}
		switch id {
		case TotalWarDungeon567:
			x.Channel, x.Town, x.UnlockQuest, x.JoinQuest, x.Event = 83, 161, 21019, 21019, 640
			path = "contents/2022/machinerevolution/etc/machinerevolution.cos"
			kind = "pre bakal"
			weekly = "max weekly play count"
			weeklyReward = "max weekly reward count"
		case BorderlineDungeon567:
			x.Channel, x.Town, x.UnlockQuest, x.JoinQuest = 95, 199, 22599, 22600
			path = "contents/2024/theborderline/etc/theborderline.cos"
			kind = "the borderline"
			weekly = "weekly max dungeon incount"
			weeklyReward = "weekly max reward count"
		}
		s, e := ReadScript(a, path)
		if e != nil {
			return nil, e
		}
		n := func(tag string) uint32 { return conquestValue(s.Cells, tag) }
		x.MinLevel = conquestValue(d.Cells, "minimum required level")
		x.Fatigue = n("need fatigue")
		x.WeeklyEntries = n(weekly)
		x.WeeklyRewards = n(weeklyReward)
		x.Seconds = n("dungeon clear limit time")
		if x.MinLevel != 110 || x.WeeklyEntries != 3 || x.WeeklyRewards != 1 || !shopTag(d, "[dungeon type]", kind) || !hasSection(d.Cells, "[disable clear reward]") {
			return nil, fmt.Errorf("legacy entry source mismatch %d", id)
		}
		if id == TotalWarDungeon567 {
			x.Capacity = conquestValue(d.Cells, "limit party count")
			if x.Fatigue != 0 || x.Seconds != 2100 || n("dungeon index") != id {
				return nil, fmt.Errorf("total war source")
			}
		} else {
			x.Capacity = n("member limit for client")
			if x.Fatigue != 30 || x.Seconds != 1800 || n("incount dungeon index") != id || n("need quest party join") != 22600 {
				return nil, fmt.Errorf("borderline source")
			}
		}
		if x.Capacity != 4 {
			return nil, fmt.Errorf("legacy member capacity")
		}
		for tag, dst := range map[string]*[4]uint32{"recruiting area": &x.Recruiting, "party waiting area": &x.Waiting} {
			a := section(s.Cells, "["+tag+"]")
			if len(a) != 4 {
				return nil, fmt.Errorf("legacy location shape")
			}
			for i, v := range a {
				if v.Type != 0 || v.Value < 0 {
					return nil, fmt.Errorf("legacy location value")
				}
				dst[i] = uint32(v.Value)
			}
			if dst[0] != x.Town {
				return nil, fmt.Errorf("legacy location town")
			}
		}
		for j := 0; j < len(resetdays); j += 2 {
			if uint32(resetdays[j]) == id {
				x.ResetDay = uint32(resetdays[j+1])
			}
		}
		if id == TotalWarDungeon567 && x.ResetDay != 6 || id == BorderlineDungeon567 && x.ResetDay != 4 {
			return nil, fmt.Errorf("legacy reset day")
		}
		for _, row := range fg {
			if !roadInts(section(row, "[dungeon index]"), int32(id)) {
				continue
			}
			if !roadInts(section(row, "[channel kind]"), int32(x.Channel)) {
				return nil, fmt.Errorf("legacy fame channel")
			}
			v := section(row, "[difficult]")
			if len(v) == 0 || len(v)%2 != 0 {
				return nil, fmt.Errorf("legacy fame rows")
			}
			for i := 0; i < len(v); i += 2 {
				if v[i+1].Type != 0 || v[i+1].Value <= 0 {
					return nil, fmt.Errorf("legacy difficulty fame")
				}
				x.Fame = append(x.Fame, uint32(v[i+1].Value))
			}
		}
		if id == TotalWarDungeon567 && !slices.Equal(x.Fame, []uint32{15951}) || id == BorderlineDungeon567 && !slices.Equal(x.Fame, []uint32{21727, 26467, 27547}) {
			return nil, fmt.Errorf("legacy fame source")
		}
		grid := firstNonEmptySection(d.Cells, "[map specification]")
		if len(grid)%4 != 0 {
			return nil, fmt.Errorf("legacy grid")
		}
		for i := 0; i < len(grid); i += 4 {
			row := grid[i : i+4]
			if (row[0].Text != "map" && row[0].Text != "boss") || row[1].Type != 0 || row[2].Type != 0 || row[3].Type != 0 || row[1].Value < 0 || row[1].Value > 6 || row[2].Value < 0 || row[2].Value > 6 || row[3].Value <= 0 {
				return nil, fmt.Errorf("legacy grid cell")
			}
			pos := [2]byte{byte(row[1].Value), byte(row[2].Value)}
			mid := uint32(row[3].Value)
			if x.Grid[pos] != 0 || x.Rooms[mid].ID != 0 || maps[mid] == "" {
				return nil, fmt.Errorf("legacy duplicate/missing map")
			}
			m, e := ReadScript(a, maps[mid])
			if e != nil {
				return nil, e
			}
			actors, e := projectMonsters(m, 140)
			if e != nil {
				return nil, e
			}
			x.Grid[pos] = mid
			x.Rooms[mid] = Room{ID: mid, X: pos[0], Y: pos[1], Source: m, Monsters: actors}
		}
		st := conquestPositions(section(d.Cells, "[start map]"), 2)
		end := conquestPositions(section(d.Cells, "[boss map]"), 2)
		if len(st) != 1 || len(end) != 1 || x.Grid[st[0]] == 0 || x.Grid[end[0]] == 0 {
			return nil, fmt.Errorf("legacy start/result")
		}
		x.Start, x.Result = x.Grid[st[0]], x.Grid[end[0]]
		if id == TotalWarDungeon567 {
			// Three real dragon maps must clear, regardless of the empty result room.
			for _, v := range []struct{ Map, Monster uint32 }{{100007882, 109015353}, {100007891, 109015103}, {100007900, 109014950}} {
				if len(x.Rooms[v.Map].Monsters) != 1 || x.Rooms[v.Map].Monsters[0].Template != v.Monster {
					return nil, fmt.Errorf("total war dragon owner")
				}
				x.FinalTargets[v.Map] = v.Monster
			}
			cl, e := textBlocks(d.Cells, "clear condition")
			if e != nil || len(cl) != 3 {
				return nil, fmt.Errorf("total war clear count")
			}
			seen := map[uint32]bool{}
			for _, c := range cl {
				v := section(c, "[clear map]")
				if len(v) != 2 || v[0].Type != 0 || v[1].Value != 1 || x.FinalTargets[uint32(v[0].Value)] == 0 || seen[uint32(v[0].Value)] {
					return nil, fmt.Errorf("total war clear source")
				}
				seen[uint32(v[0].Value)] = true
			}
			// Named overlays are authored in COS, not separate regular dungeon rooms.
			locals, e := textSingleBlock(s.Cells, "local monster")
			if e != nil {
				return nil, e
			}
			named, e := textBlocks(locals, "named")
			if e != nil || len(named) != 3 {
				return nil, fmt.Errorf("total war named")
			}
			for _, v := range named {
				mid := conquestValue(v, "map index")
				m, e := ReadScript(a, maps[mid])
				if e != nil {
					return nil, e
				}
				actors, e := projectMonsters(m, 140)
				if e != nil || len(actors) != 1 {
					return nil, fmt.Errorf("total war named actor")
				}
				if _, ok := x.Rooms[mid]; !ok {
					x.Rooms[mid] = Room{ID: mid, Source: m, Monsters: actors}
				}
			}
		} else {
			x.FinalTargets[100010756] = 109016376
			if len(x.Rooms[x.Result].Monsters) != 1 || x.Rooms[x.Result].Monsters[0].Template != 109016376 {
				return nil, fmt.Errorf("boundary final actor")
			}
			pre, e := textSingleBlock(s.Cells, "minimap preset")
			if e != nil {
				return nil, e
			}
			byMonster := map[uint32][]uint32{}
			for i := 0; i < len(pre); {
				if pre[i].Text != "[preset]" {
					return nil, fmt.Errorf("boundary preset header")
				}
				i++
				j := i
				for i < len(pre) && pre[i].Type == 0 {
					i++
				}
				v := pre[j:i]
				if len(v) < 3 || len(v) > 5 {
					return nil, fmt.Errorf("boundary preset shape")
				}
				mob := uint32(v[0].Value)
				for _, m := range v[2:] {
					mid := uint32(m.Value)
					if x.Rooms[mid].ID == 0 {
						return nil, fmt.Errorf("boundary unknown map")
					}
					byMonster[mob] = append(byMonster[mob], mid)
				}
				last := x.Rooms[byMonster[mob][len(byMonster[mob])-1]]
				if len(last.Monsters) != 1 || last.Monsters[0].Template != mob {
					return nil, fmt.Errorf("boundary named boss owner")
				}
			}
			paths, e := textBlocks(s.Cells, "warp object route")
			if e != nil || len(paths) != 6 {
				return nil, fmt.Errorf("boundary routes")
			}
			seen := map[string]bool{}
			for i, v := range paths {
				if conquestValue(v, "id") != uint32(i+1) {
					return nil, fmt.Errorf("boundary route index")
				}
				next := section(v, "[next grid]")
				if len(next) != 15 {
					return nil, fmt.Errorf("boundary route extent")
				}
				seq := []uint32{x.Start}
				for j := 2; j < len(next); j += 3 {
					mob := uint32(next[j].Value)
					if len(byMonster[mob]) == 0 {
						return nil, fmt.Errorf("boundary route actor")
					}
					seq = append(seq, byMonster[mob]...)
				}
				if seq[1] != 100010758 || seq[len(seq)-1] != x.Result || len(seq) != 12 {
					return nil, fmt.Errorf("boundary route order")
				}
				key := fmt.Sprint(seq)
				if seen[key] {
					return nil, fmt.Errorf("boundary duplicate route")
				}
				seen[key] = true
				x.Routes = append(x.Routes, seq)
			}
			setting, e := textSingleBlock(s.Cells, "part of memory setting")
			if e != nil {
				return nil, e
			}
			mem, e := textBlocks(setting, "part of memory")
			if e != nil || len(mem) != 9 {
				return nil, fmt.Errorf("boundary memory source")
			}
			for _, v := range mem {
				passive := conquestValue(v, "passive id")
				b := section(v, "[on acquire benefit]")
				if passive < 109117556 || passive > 109117564 || len(b) != 3 {
					return nil, fmt.Errorf("boundary memory rule")
				}
				var r [3]uint32
				for i, z := range b {
					if z.Type != 0 || z.Value < 0 {
						return nil, fmt.Errorf("boundary memory value")
					}
					r[i] = uint32(z.Value)
				}
				x.Memory[passive] = r
			}
		}
		for _, v := range rewardblocks {
			if len(v) < 4 || v[0].Type != 0 || uint32(v[0].Value) != id {
				continue
			}
			roots, e := parseLegacyRewardRoots567(v)
			if e != nil {
				return nil, e
			}
			x.RewardRoots = roots
		}
		if len(x.RewardRoots) == 0 {
			return nil, fmt.Errorf("legacy rewards missing")
		}
		for _, root := range x.RewardRoots {
			if root.Kind != 0 {
				continue
			}
			path := stackIndex[root.Recipe]
			if path == "" {
				return nil, fmt.Errorf("legacy reward carrier %d missing", root.Recipe)
			}
			recipe, e := ReadScript(a, path)
			if e != nil {
				return nil, e
			}
			v := section(recipe.Cells, "[stackable type]")
			if len(v) != 2 || v[0].Text != "[booster]" || !hasSection(recipe.Cells, "[booster info]") {
				return nil, fmt.Errorf("legacy reward carrier %d kind", root.Recipe)
			}
		}
		out[x.Channel] = x
	}
	return out, nil
}

// Exact current special-reward root grammar, retained without rolling any
// nested recipe until the independently validated owned reward interpreter
// is available. Kind0 normal roots are not literal grantable item templates.
func parseLegacyRewardRoots567(c []pvf.Token) ([]LegacyRewardRoot567, error) {
	v, e := textBlockInts(c)
	if e != nil || len(v) < 4 || v[1] != 0 || (v[0] == TotalWarDungeon567 && v[2] != -1 || v[0] == BorderlineDungeon567 && v[2] != 1) || v[3] != 1 {
		return nil, fmt.Errorf("legacy reward root header")
	}
	v = v[4:]
	var out []LegacyRewardRoot567
	for len(v) > 0 {
		if len(v) < 6 {
			return nil, fmt.Errorf("legacy reward root short")
		}
		r := LegacyRewardRoot567{Recipe: uint32(v[0]), Kind: uint32(v[1])}
		if v[0] <= 0 || v[1] < 0 || !(v[1] <= 5 || v[1] == 1000 || v[1] == 1001) {
			return nil, fmt.Errorf("legacy reward identity")
		}
		if v[2] == -1 {
			if len(v) < 8 || v[3] < 0 || v[4] < 0 {
				return nil, fmt.Errorf("legacy reward selector")
			}
			r.Difficulty, r.Subselector = uint32(v[3]), uint32(v[4])
			v = v[5:]
		} else {
			if v[2] < 0 {
				return nil, fmt.Errorf("legacy difficulty")
			}
			r.Difficulty = uint32(v[2])
			v = v[3:]
		}
		if len(v) < 3 || v[0] < 0 || v[1] < 0 || v[2] <= 0 || r.Difficulty > 4 {
			return nil, fmt.Errorf("legacy reward root value")
		}
		r.Weight, r.Flag, r.Count = uint32(v[0]), uint32(v[1]), uint32(v[2])
		v = v[3:]
		if r.Kind == 1 || r.Kind == 1001 {
			if len(v) == 0 || v[0] < 0 {
				return nil, fmt.Errorf("legacy reward condition")
			}
			k := uint32(v[0])
			r.Condition = &k
			v = v[1:]
		}
		out = append(out, r)
	}
	return out, nil
}
