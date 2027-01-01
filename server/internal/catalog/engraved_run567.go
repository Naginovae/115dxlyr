package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"time"
)

const EngravedCTP567 = "contents/2026/engravednightmare/etc/engravednightmare.ctp"
const EngravedCTPSHA567 = "fd010440563098d74f84fb7f3e48aa03a8e61e7410f2156f57f6b8cce3c40689"

type EngravedPhaseReward567 struct{ Percent, Item, Count uint32 }
type EngravedRoute567 struct {
	DungeonID                                uint32
	Maps                                     []uint32
	Rooms                                    map[uint32]Room
	TrialMap, TrialBoss, FinalMap, FinalBoss uint32
	Rewards                                  []EngravedPhaseReward567
	TrialSeconds, ChallengeSeconds           uint32
}
type EngravedRules567 struct {
	Source                                                                                                string
	MinimumLevel, Prerequisite, CounterDungeon, WeeklyEntries, WeeklyRewards, LimitSeconds, RotationWeeks uint32
	RotationStart                                                                                         time.Time
	Routes                                                                                                map[uint32]EngravedRoute567
	Items                                                                                                 map[uint32]Item
}

// This is an isolated resource projection, not a 56.7.15 packet handler.
// In particular a route is not selected by guessing what "weekly rotation term" means.
func LoadEngravedRules567(a *pvf.Archive) (*EngravedRules567, error) {
	if a == nil || a.Snapshot().Checksum != LateQuestResourceSource {
		return nil, fmt.Errorf("engraved original PVF required")
	}
	t, e := a.CachedCompiledTable(EngravedCTP567)
	if e != nil {
		return nil, e
	}
	if t.SHA256 != EngravedCTPSHA567 {
		return nil, fmt.Errorf("engraved CTP identity mismatch")
	}
	children := func(parent int, name string) []pvf.CompiledRecord {
		var x []pvf.CompiledRecord
		for _, r := range t.Records {
			if r.Parent == parent && r.Name == "["+name+"]" {
				x = append(x, r)
			}
		}
		return x
	}
	var err error
	one := func(parent int, name string) pvf.CompiledRecord {
		x := children(parent, name)
		if len(x) != 1 {
			err = fmt.Errorf("engraved [%s] under %d", name, parent)
			return pvf.CompiledRecord{Index: -2}
		}
		return x[0]
	}
	ints := func(r pvf.CompiledRecord) []uint32 {
		x := make([]uint32, len(r.Cells))
		for i, c := range r.Cells {
			if c.Type != 4 || c.Number != float64(uint32(c.Number)) {
				err = fmt.Errorf("engraved numeric %s", r.Name)
				return nil
			}
			x[i] = uint32(c.Number)
		}
		return x
	}
	num := func(parent int, name string) uint32 {
		v := ints(one(parent, name))
		if len(v) != 1 {
			err = fmt.Errorf("engraved scalar %s", name)
			return 0
		}
		return v[0]
	}
	eq := func(v []uint32, w ...uint32) bool {
		if len(v) != len(w) {
			return false
		}
		for i := range w {
			if v[i] != w[i] {
				return false
			}
		}
		return true
	}
	x := &EngravedRules567{Source: a.Snapshot().Checksum, MinimumLevel: num(-1, "recommand level for client"), Prerequisite: num(-1, "need quest party join"), CounterDungeon: num(-1, "incount dungeon index"), WeeklyEntries: num(-1, "weekly max dungeon incount"), WeeklyRewards: num(-1, "weekly max reward count"), LimitSeconds: num(-1, "dungeon clear limit time"), RotationWeeks: num(-1, "weekly rotation term"), Routes: map[uint32]EngravedRoute567{}, Items: map[uint32]Item{}}
	if num(-1, "member limit for client") != 1 || num(-1, "need fatigue") != 0 || !eq(ints(one(-1, "recruiting area")), 253, 1, 1750, 336) || !eq(ints(one(-1, "party waiting area")), 253, 1, 1750, 336) || x.MinimumLevel != 115 || x.Prerequisite != 22600 || x.CounterDungeon != 100005274 || x.WeeklyEntries != 1 || x.WeeklyRewards != 2 || x.LimitSeconds != 3600 || x.RotationWeeks != 4 || err != nil {
		return nil, fmt.Errorf("engraved admission mismatch: %v", err)
	}
	rot := one(-1, "rotation start time")
	if len(rot.Cells) != 1 || rot.Cells[0].Type != 1 {
		return nil, fmt.Errorf("engraved rotation date")
	}
	x.RotationStart, e = time.ParseInLocation("2006-01-02 15:04:05", rot.Cells[0].Text, time.FixedZone("CN", 8*3600))
	if e != nil {
		return nil, e
	}
	const prefix = "contents/2026/engravednightmare/dungeon/"
	ds, e := roadScripts(a, "dungeon", map[uint32]string{100005274: prefix + "delezie/100005274_delezie.dgn", 100005273: prefix + "blackkearth/100005273_blackkearth.dgn"})
	if e != nil {
		return nil, e
	}
	ms, e := roadScripts(a, "map", map[uint32]string{100017784: prefix + "blackkearth/map/astaroth.map", 100017785: prefix + "blackkearth/map/phaseshift_tiamet.map", 100017786: prefix + "blackkearth/map/phaseshift_berias.map", 100017787: prefix + "blackkearth/map/lobby.map", 100017788: prefix + "blackkearth/map/terrorknight_astaroth.map", 100017789: prefix + "delezie/map/100017789_lobby.map", 100017790: prefix + "delezie/map/100017790_trial_delezie.map", 100017791: prefix + "delezie/map/100017791_theonebeyonddeath_realworld.map", 100017792: prefix + "delezie/map/100017792_theonebeyonddeath_deathworld.map"})
	if e != nil {
		return nil, e
	}
	for _, d := range children(one(-1, "dungeon info").Index, "dungeon") {
		id := num(d.Index, "dungeon index")
		r := EngravedRoute567{DungeonID: id, Rooms: map[uint32]Room{}}
		sc, ok := ds[id]
		if !ok || x.Routes[id].DungeonID != 0 {
			return nil, fmt.Errorf("unknown engraved dungeon")
		}
		for _, phase := range children(d.Index, "phase info") {
			n := num(phase.Index, "phase number")
			typ := one(phase.Index, "phase type")
			boss := num(phase.Index, "boss monster index")
			secs := num(phase.Index, "limit time")
			if len(typ.Cells) != 1 || secs != 600 {
				return nil, fmt.Errorf("engraved phase shape")
			}
			if n == 1 && typ.Cells[0].Text == "reward" && r.TrialBoss == 0 {
				r.TrialBoss, r.TrialSeconds = boss, secs
				vals := ints(one(phase.Index, "rewards"))
				if len(vals) != 25 {
					return nil, fmt.Errorf("engraved reward rows")
				}
				for i := 0; i < len(vals); i += 5 {
					v := vals[i : i+5]
					if v[0] != uint32((i/5+1)*20) || v[1] != boss || v[2] != v[0] || v[3] != 10428266 || v[4] == 0 {
						return nil, fmt.Errorf("engraved reward row")
					}
					r.Rewards = append(r.Rewards, EngravedPhaseReward567{v[0], v[3], v[4]})
				}
			} else if n == 2 && typ.Cells[0].Text == "challenge" && r.FinalBoss == 0 && len(children(phase.Index, "coin block")) == 1 {
				r.FinalBoss, r.ChallengeSeconds = boss, secs
			} else {
				return nil, fmt.Errorf("engraved phase mismatch")
			}
		}
		if err != nil || r.TrialBoss == 0 || r.FinalBoss == 0 {
			return nil, fmt.Errorf("engraved phase parse: %v", err)
		}
		if id == 100005274 {
			r.Maps = []uint32{100017789, 100017790, 100017791, 100017792}
			r.TrialMap, r.FinalMap = 100017790, 100017791
			if r.TrialBoss != 109019855 || r.FinalBoss != 109019854 {
				return nil, fmt.Errorf("engraved Delezie bosses")
			}
		} else {
			r.Maps = []uint32{100017787, 100017784, 100017785, 100017786, 100017788}
			r.TrialMap, r.FinalMap = 100017784, 100017788
			if r.TrialBoss != 109019853 || r.FinalBoss != 109019856 {
				return nil, fmt.Errorf("engraved Black Earth bosses")
			}
		}
		grid := firstNonEmptySection(sc.Cells, "[map specification]")
		if len(grid) != 4*len(r.Maps) {
			return nil, fmt.Errorf("engraved grid")
		}
		for i, mapID := range r.Maps {
			row := grid[4*i : 4*i+4]
			if (row[0].Text != "map" && row[0].Text != "boss") || !roadInts(row[1:], int32(i), 0, int32(mapID)) {
				return nil, fmt.Errorf("engraved room order")
			}
			m := ms[mapID]
			actors, er := projectMonsters(m, 145)
			if er != nil {
				return nil, er
			}
			if mapID == r.TrialMap || mapID == r.FinalMap {
				want := r.TrialBoss
				rank := byte(0)
				if mapID == r.FinalMap {
					want = r.FinalBoss
					rank = 3
				}
				if len(actors) != 1 || actors[0].Template != want || actors[0].Rank != rank {
					return nil, fmt.Errorf("engraved actor mismatch %d", mapID)
				}
			} else if len(actors) != 0 {
				return nil, fmt.Errorf("engraved auxiliary actor mismatch")
			}
			r.Rooms[mapID] = Room{ID: mapID, X: byte(i), Y: 0, Source: m, Monsters: actors}
		}
		clear, er := textSingleBlock(sc.Cells, "clear condition")
		if er != nil || !roadInts(section(clear, "[hunt boss]"), int32(r.FinalBoss), 1) || !hasSection(sc.Cells, "[ignore default dungeon clear]") || !hasSection(sc.Cells, "[disable clear reward]") || !hasSection(sc.Cells, "[disable drop item]") || !hasSection(sc.Cells, "[disable exp]") {
			return nil, fmt.Errorf("engraved clear rules")
		}
		x.Routes[id] = r
	}
	if len(x.Routes) != 2 {
		return nil, fmt.Errorf("engraved routes")
	}
	stacks, e := roadScripts(a, "stackable", map[uint32]string{10429026: "stackable/10429001/10429026.stk", 10429028: "stackable/10429001/10429028.stk", 10428266: "stackable/10428001/10428266.stk"})
	if e != nil {
		return nil, e
	}
	for id, s := range stacks {
		v, er := ProjectBoxItem(id, s, true)
		if er != nil {
			return nil, er
		}
		x.Items[id] = v
	}
	box := x.Items[10429026]
	// Exact mixed category whose selection num=0 means all candidates, per old
	// PvfSelectionTable.RequiredCount. No general normalization of compound boxes.
	cat, er := textSingleBlock(box.Source.Cells, "booster select category")
	if er != nil || len(cat) != 10 || !roadInts(cat[:2], 0, 0) || cat[2].Text != "[stackable]" || !roadInts(cat[3:5], 10429028, 1) || cat[5].Text != "[/stackable]" || cat[6].Text != "[equipment]" || !roadInts(cat[7:9], 100333546, 1) || cat[9].Text != "[/equipment]" || !roadInts(section(box.Source.Cells, "[booster selection num]"), 0) {
		return nil, fmt.Errorf("engraved mixed selector mismatch")
	}
	title, e := roadScripts(a, "equipment", map[uint32]string{100333546: "equipment/character/common/title/100333546.equ"})
	if e != nil {
		return nil, e
	}
	s := title[100333546]
	if len(section(s.Cells, "[equipment type]")) != 2 || section(s.Cells, "[equipment type]")[0].Text != "[title name]" || !roadInts(section(s.Cells, "[equipment type]")[1:], 1) || len(section(s.Cells, "[expiration date]")) != 0 || len(section(s.Cells, "[usable period]")) != 0 {
		return nil, fmt.Errorf("engraved title mismatch")
	}
	x.Items[100333546] = Item{ID: 100333546, Kind: "[title name]", Source: s}
	if x.Items[10429028].Kind != "[random disguise]" || x.Items[10428266].Kind != "[material]" {
		return nil, fmt.Errorf("engraved reward types")
	}
	return x, nil
}
