package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"math"
	"slices"
)

type SeaRoutes567 struct {
	Dungeons Dungeons
	Fame     map[uint32][]uint32
	Gates    map[[2]uint32]bool
}

func SeaDungeon567(id uint32) bool { return id >= 100005062 && id <= 100005065 }

func (d Dungeon) SeaRoute567() bool {
	if !SeaDungeon567(d.ID) || d.QuestID != 0 {
		return false
	}
	t := section(d.Source.Cells, "[dungeon type]")
	return len(t) == 1 && t[0].Type == 6 && (t[0].Text == "sky of thousand seas normal" || t[0].Text == "sky of thousand seas gold a" || t[0].Text == "sky of thousand seas gold b")
}
func (d Dungeon) SeaAllowsMove567(from, to [2]byte) bool {
	return d.seaExits567[ConquestWarp{from, to}]
}

// Source-determined permissions, routes, rates and world-map entries (no
// historical quest grants). These four world-map entries are unconditional
// -1 within source maps 408/409; town permission still requires level 115.
func ImportSeaRoutes567(a *pvf.Archive) (SeaRoutes567, error) {
	out := SeaRoutes567{Dungeons: Dungeons{Source: a.Snapshot()}, Fame: map[uint32][]uint32{}, Gates: map[[2]uint32]bool{}}
	ids, e := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if e != nil {
		return out, e
	}
	maps, e := ordinaryIndexedPaths(a, "list/map.lst")
	if e != nil {
		return out, e
	}
	worlds, e := ordinaryIndexedPaths(a, "list/worldmap.lst")
	if e != nil {
		return out, e
	}
	for _, g := range []struct{ town, world uint32 }{{241, 408}, {242, 409}} {
		s, e := ResolveScript(a, worlds[g.world])
		if e != nil {
			return out, e
		}
		b, e := textSingleBlock(s.Cells, "dungeon")
		if e != nil {
			return out, e
		}
		for id := uint32(100005062); id <= 100005065; id++ {
			found := false
			for i := 0; i+1 < len(b); i++ {
				if b[i].Type == 0 && uint32(b[i].Value) == id && b[i+1].Type == 0 && b[i+1].Value == -1 {
					found = true
				}
			}
			if !found {
				return out, fmt.Errorf("sea gate %d does not authorize %d", g.world, id)
			}
		}
		out.Gates[[2]uint32{g.town, 1}] = true
	}
	raw, e := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if e != nil {
		return out, e
	}
	groups, e := textBlocks(raw, "specific info")
	if e != nil {
		return out, e
	}
	modes := []string{"normal", "expert", "master", "king", "slayer"}
	for id := uint32(100005062); id <= 100005065; id++ {
		s, e := ResolveScript(a, ids[id])
		if e != nil {
			return out, e
		}
		n := 1
		if id == 100005064 {
			n = 5
		}
		for _, g := range groups {
			x, _, ok := ordinarySingleInt(g, "[dungeon index]")
			if !ok || x != int64(id) {
				continue
			}
			b, e := textSingleBlock(g, "difficult")
			if e != nil || len(b) != 2*n || out.Fame[id] != nil {
				return out, fmt.Errorf("sea %d invalid fame rows", id)
			}
			for i := 0; i < n; i++ {
				if b[2*i].Text != modes[i] || b[2*i+1].Type != 0 || b[2*i+1].Value < 0 {
					return out, fmt.Errorf("sea %d invalid fame mode", id)
				}
				out.Fame[id] = append(out.Fame[id], uint32(b[2*i+1].Value))
			}
		}
		if len(out.Fame[id]) != n {
			return out, fmt.Errorf("sea %d fame absent", id)
		}
		lv, _, ok := ordinarySingleInt(s.Cells, "[minimum required level]")
		if !ok || lv != 115 {
			return out, fmt.Errorf("sea %d level", id)
		}
		levels := section(s.Cells, "[difficulty level]")
		if len(levels) != 5 {
			return out, fmt.Errorf("sea %d difficulty", id)
		}
		for i, v := range levels {
			want := int32(0)
			if i < n {
				want = 1
			}
			if v.Type != 0 || v.Value != want {
				return out, fmt.Errorf("sea %d difficulty policy", id)
			}
		}
		if !hasSection(s.Cells, "[exclude monster random drop]") || !hasSection(s.Cells, "[exclude clearreward drop]") {
			return out, fmt.Errorf("sea %d reward policy changed", id)
		}
		var starts []int
		for i, t := range s.Cells {
			if t.Type == 3 && t.Text == "[maze info]" {
				starts = append(starts, i)
			}
		}
		if len(starts) == 0 || len(starts) > 256 {
			return out, fmt.Errorf("sea %d no maze", id)
		}
		end := 0
		for i, t := range s.Cells {
			if t.Type == 3 && t.Text == "[/boss map]" {
				end = i + 1
			}
		}
		if end <= starts[len(starts)-1] {
			return out, fmt.Errorf("sea %d maze extent", id)
		}
		starts = append(starts, end)
		for i, start := range starts[:len(starts)-1] {
			block := s.Cells[start:starts[i+1]]
			p := s
			p.Cells = slices.Concat(s.Cells[:starts[0]], block, s.Cells[end:])
			d, e := projectMaze(id, p, false)
			if e != nil {
				return out, e
			}
			d.Source = s
			d.MazeIndex = byte(i)
			d.MinimumLevel = uint32(lv)
			d.MinimumFame = out.Fame[id][0]
			if !d.SeaRoute567() {
				return out, fmt.Errorf("sea %d identity", id)
			}
			if w, present, ok := ordinarySingleInt(block, "[maze chance rate]"); present {
				if !ok || w <= 0 || w > math.MaxUint32 {
					return out, fmt.Errorf("sea %d maze weight", id)
				}
				d.MazeWeight = uint32(w)
			} else {
				d.MazeWeight = 1
			}
			if id <= 100005063 {
				f, _, ok := ordinarySingleInt(s.Cells, "[use fatigue only start dungeon]")
				m, _, okM := ordinarySingleInt(s.Cells, "[minimum enter fatigue]")
				if !ok || !okM || f != 8 || m != 1 {
					return out, fmt.Errorf("sea %d fixed fatigue", id)
				}
				d.EntryFatigue = uint16(f)
				d.MinimumFatigue = uint16(m)
				d.FatigueStartOnly = true
				if id == 100005063 {
					v := section(s.Cells, "[required item]")
					if len(v) != 3 || v[0].Type != 0 || v[0].Value != 10401345 || v[1].Type != 0 || v[1].Value != 1 || v[2].Type != 0 || v[2].Value != 1 {
						return out, fmt.Errorf("sea %d ticket", id)
					}
					d.EntryCosts = []DungeonEntryCost{{Item: 10401345, Count: 1, Items: []uint32{10401345}}}
				}
			} else {
				f, _, ok := ordinarySingleInt(s.Cells, "[room use fatigue]")
				if !ok || f < 1 || f > 2 {
					return out, fmt.Errorf("sea %d room fatigue", id)
				}
				d.SeaRoomFatigue567 = uint16(f)
			}
			greed := section(block, "[greed]")
			if len(greed) != 1 {
				return out, fmt.Errorf("sea %d greed", id)
			}
			d.seaExits567, e = conquestExits(d, nil, greed[0].Text)
			if e != nil {
				return out, e
			}
			if e = (Conquest{}).checkRoute(d, d.seaExits567); e != nil {
				return out, fmt.Errorf("sea %d maze %d: %w", id, i, e)
			}
			for j := range d.Rooms {
				room := &d.Rooms[j]
				room.Source, e = ResolveScript(a, maps[room.ID])
				if e != nil {
					return out, e
				}
				room.Monsters, e = projectMonsters(room.Source, d.Basis)
				if e != nil {
					return out, e
				}
				if [2]byte{room.X, room.Y} == d.Boss {
					d.ClearMap = room.ID
					if !slices.ContainsFunc(room.Monsters, func(m Monster) bool { return m.Rank == 3 }) {
						return out, fmt.Errorf("sea %d maze %d no boss", id, i)
					}
				}
			}
			out.Dungeons.Dungeons = append(out.Dungeons.Dungeons, d)
		}
	}
	ground, e := seaGroundTables567(a)
	if e != nil {
		return out, e
	}
	for i := range out.Dungeons.Dungeons {
		d := &out.Dungeons.Dungeons[i]
		d.seaGround567 = ground[d.ID]
	}
	if e = ImportAICharacters(a, &out.Dungeons); e != nil {
		return out, e
	}
	return out, nil
}
