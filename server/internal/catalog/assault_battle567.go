package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

// AssaultScene567 contains only the authored Harlem assault dungeon and maps.
// No scene from the ordinary dungeon owner is substituted.
type AssaultScene567 struct {
	Dungeon    Dungeon
	Doors      map[uint32]byte
	clearRules Gameplay
}
type AssaultBattlePlan567 struct {
	Plan     *AssaultPlan567
	Scenes   map[uint32]AssaultScene567
	verified bool
}

func (p *AssaultBattlePlan567) Verified() bool { return p != nil && p.verified && p.Plan.Verified() }
func (s AssaultScene567) CardGold(level uint32) (uint32, error) {
	d := s.Dungeon
	// Old native PvF DungeonDrops.GoldBasis falls back to player level when
	// [gold control basis level] is absent, not the encounter's basis level 98.
	gold, present, ok := ordinarySingleInt(d.Source.Cells, "[gold control basis level]")
	if !ok {
		return 0, fmt.Errorf("malformed gold basis")
	}
	if !present || gold == 0 {
		gold = int64(level)
	}
	if gold < 1 || gold > 255 {
		return 0, fmt.Errorf("invalid assault clear gold basis")
	}
	d.Basis = int32(gold)
	if hasSection(d.Source.Cells, "[disable clear gold reward]") || hasSection(d.Source.Cells, "[disable card reward]") {
		return 0, nil
	}
	return s.clearRules.RollClearGold(d, d.Difficulty, nil)
}
func (s AssaultScene567) Room(id uint32) (Room, bool) {
	for _, r := range s.Dungeon.Rooms {
		if r.ID == id {
			return r, true
		}
		for _, l := range r.LayerRooms {
			if l.ID == id {
				return l, true
			}
		}
	}
	return Room{}, false
}
func (s AssaultScene567) Move(from, to uint32) bool {
	a, ok := s.Room(from)
	if !ok {
		return false
	}
	b, ok := s.Room(to)
	if !ok {
		return false
	}
	dx, dy := int(b.X)-int(a.X), int(b.Y)-int(a.Y)
	var f, g byte
	switch {
	case dx == 1 && dy == 0:
		f, g = 1, 4
	case dx == -1 && dy == 0:
		f, g = 4, 1
	case dx == 0 && dy == -1:
		f, g = 2, 8
	case dx == 0 && dy == 1:
		f, g = 8, 2
	default:
		return false
	}
	return s.Doors[from]&f != 0 && s.Doors[to]&g != 0
}
func LoadAssaultBattlePlan567(a *pvf.Archive) (*AssaultBattlePlan567, error) {
	p, e := LoadAssaultPlan567(a)
	if e != nil {
		return nil, e
	}
	out := &AssaultBattlePlan567{Plan: p, Scenes: map[uint32]AssaultScene567{}}
	rules := Gameplay{Rules: map[string]Script{}}
	for _, name := range []string{"itemdropinfo_common.etc", "itemdropinfo_clearreward.etc"} {
		v := assaultBattleSources567[name]
		x, e := ReadScript(a, v.Path)
		if e != nil || x.SHA256 != v.SHA {
			return nil, fmt.Errorf("assault reward source mismatch %s", name)
		}
		rules.Rules[v.Path] = x
	}
	for id := range p.Missions {
		v := assaultSources567[fmt.Sprintf("dungeon-%d", id)]
		src, e := ReadScript(a, v.Path)
		if e != nil || src.SHA256 != v.SHA {
			return nil, fmt.Errorf("assault dungeon source")
		}
		d, e := projectMaze(id, src, false)
		if e != nil {
			return nil, e
		}
		d.Difficulty = byte(p.Missions[id].Difficulty)
		size := section(src.Cells, "[size]")
		grid := section(src.Cells, "[greed]")
		if len(size) != 2 || len(grid) != 1 {
			return nil, fmt.Errorf("assault grid")
		}
		rows := strings.Fields(grid[0].Text)
		w, h := int(size[0].Value), int(size[1].Value)
		if len(rows) != h {
			return nil, fmt.Errorf("assault grid height %d", id)
		}
		for _, row := range rows {
			if len(row) != w*2 {
				return nil, fmt.Errorf("assault grid width %d", id)
			}
			for i := 0; i < len(row); i += 2 {
				if row[i] != row[i+1] || row[i] < 'A' || row[i] > 'P' {
					return nil, fmt.Errorf("invalid door grid %d", id)
				}
			}
		}
		scene := AssaultScene567{Doors: map[uint32]byte{}, clearRules: rules}
		start, boss := uint32(0), uint32(0)
		for i := range d.Rooms {
			r := &d.Rooms[i]
			if int(r.X) >= w || int(r.Y) >= h {
				return nil, fmt.Errorf("outside grid")
			}
			door := rows[r.Y][int(r.X)*2] - 'A'
			scene.Doors[r.ID] = door
			load := func(mid uint32) (Room, error) {
				v := assaultBattleSources567[fmt.Sprintf("map-%d", mid)]
				if v.Path == "" {
					return Room{}, fmt.Errorf("missing assault map %d", mid)
				}
				s, e := ReadScript(a, v.Path)
				if e != nil || s.SHA256 != v.SHA {
					return Room{}, fmt.Errorf("assault map source %d", mid)
				}
				m, e := projectMonsters(s, d.Basis)
				if e != nil {
					return Room{}, e
				}
				return Room{ID: mid, X: r.X, Y: r.Y, Source: s, Monsters: m}, nil
			}
			base, e := load(r.ID)
			if e != nil {
				return nil, e
			}
			r.Source, r.Monsters = base.Source, base.Monsters
			for _, mid := range r.Layered {
				l, e := load(mid)
				if e != nil {
					return nil, e
				}
				r.LayerRooms = append(r.LayerRooms, l)
				scene.Doors[mid] = door
			}
			if [2]byte{r.X, r.Y} == d.Start {
				start = r.ID
			}
			if [2]byte{r.X, r.Y} == d.Boss {
				boss = r.ID
				d.ClearMap = r.ID
				if len(r.Layered) > 0 {
					d.ClearMap = r.Layered[len(r.Layered)-1]
				}
			}
		}
		if start == 0 || boss == 0 {
			return nil, fmt.Errorf("missing assault start/boss %d", id)
		}
		scene.Dungeon = d
		r, ok := scene.Room(d.ClearMap)
		if !ok {
			return nil, fmt.Errorf("missing assault clear map")
		}
		hasBoss := false
		for _, m := range r.Monsters {
			hasBoss = hasBoss || m.Rank == 3 && m.Team != 0
		}
		if !hasBoss {
			return nil, fmt.Errorf("missing assault boss %d", id)
		}
		reached := map[uint32]bool{start: true}
		for i := 0; i < len(d.Rooms); i++ {
			for _, u := range d.Rooms {
				if !reached[u.ID] {
					continue
				}
				for _, v := range d.Rooms {
					if scene.Move(u.ID, v.ID) {
						reached[v.ID] = true
					}
				}
			}
		}
		if !reached[boss] {
			return nil, fmt.Errorf("unreachable assault boss %d", id)
		}
		out.Scenes[id] = scene
	}
	out.verified = true
	return out, nil
}
