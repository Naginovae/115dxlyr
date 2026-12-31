package catalog

import (
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

// The original Odyssey JSON contains the map IDs of same-cell scenes but
// only the actors of the base maps. A number of [hunt boss] targets exist
// exclusively on the last layer, sometimes past the marked boss cell.
func PrepareOdysseyDungeons(a *pvf.Archive, ds *Dungeons) error {
	if a == nil || ds == nil || ds.Source.Checksum != a.Snapshot().Checksum {
		return fmt.Errorf("odyssey scene source mismatch")
	}
	index, err := a.Tokens("list/map.lst")
	if err != nil {
		return err
	}
	paths, err := IndexedPaths(index)
	if err != nil {
		return err
	}
	prepared := slices.Clone(ds.Dungeons)
	for i := range prepared {
		d := &prepared[i]
		d.Rooms = slices.Clone(d.Rooms)
		for j := range d.Rooms {
			r := &d.Rooms[j]
			if len(r.Layered) == 0 {
				continue
			}
			layers := Dungeons{Dungeons: []Dungeon{{Basis: d.Basis}}}
			for _, id := range r.Layered {
				src, err := ResolveScript(a, paths[id])
				if err != nil {
					return fmt.Errorf("odyssey %d layer %d: %w", d.ID, id, err)
				}
				monsters, err := projectMonsters(src, d.Basis)
				if err != nil {
					return fmt.Errorf("odyssey %d layer %d: %w", d.ID, id, err)
				}
				layers.Dungeons[0].Rooms = append(layers.Dungeons[0].Rooms, Room{
					ID: id, X: r.X, Y: r.Y, Source: src, Monsters: monsters,
				})
			}
			if err := ImportAICharacters(a, &layers); err != nil {
				return fmt.Errorf("odyssey %d room %d: %w", d.ID, r.ID, err)
			}
			r.LayerRooms = layers.Dungeons[0].Rooms
		}
		if _, err := ConfigureOdysseyMaze(d); err != nil {
			return fmt.Errorf("odyssey %d: %w", d.ID, err)
		}
	}
	ds.Dungeons = prepared
	return nil
}

type OdysseyMaze struct {
	Difficulty  byte
	Group       int32
	Hunt        uint32
	Gate        [2]byte
	GateHunt    uint32
	Exits       map[ConquestWarp]bool
	Warps       map[ConquestWarp]bool
	NonBlocking map[uint32]map[uint16]bool
}

// The shared monster projection does not preserve the cinematic tags.
// Keep these actors in the scene (their row numbers drive the cutscene),
// but never require their death for an ordinary door or roll loot on them.
func odysseyNonBlocking(room Room) (map[uint16]bool, error) {
	rows := section(room.Source.Cells, "[monster]")
	var out map[uint16]bool
	for _, m := range room.Monsters {
		if len(rows) < 8 || conquestUint(rows[0]) != m.Template {
			return nil, fmt.Errorf("odyssey %d actor row %d mismatch", room.ID, m.Row)
		}
		rows = rows[8:]
		scripted := m.Team == 0
		for len(rows) > 0 && rows[0].Type == 6 {
			tag := strings.ToLower(rows[0].Text)
			rows = rows[1:]
			switch tag {
			case "[npc]":
				scripted = true
				if len(rows) == 0 || rows[0].Type != 0 {
					return nil, fmt.Errorf("odyssey %d NPC row %d", room.ID, m.Row)
				}
				rows = rows[1:]
			case "[cinematic]", "[dummy]", "[displayhuntdummy]":
				scripted = true
			}
		}
		if scripted {
			if out == nil {
				out = make(map[uint16]bool)
			}
			out[uint16(4096+m.Row)] = true
		}
	}
	return out, nil
}

// ConfigureOdysseyMaze is also used on a selected dungeon from a prebuilt
// catalog. Never silently substitute a base room's boss for a missing layer.
func ConfigureOdysseyMaze(d *Dungeon) (OdysseyMaze, error) {
	var rules OdysseyMaze
	t := d.Source.Cells
	difficulty := conquestValue(t, "designate dungeon difficulty")
	fatigue := conquestValue(t, "use fatigue only start dungeon")
	if conquestText(t, "dungeon mode script") != "arad odyssey" || difficulty > 4 ||
		!d.FatigueStartOnly || fatigue < 1 || fatigue > 65535 || conquestValue(t, "minimum enter fatigue") != 1 {
		return rules, fmt.Errorf("invalid odyssey dungeon rules")
	}
	rules.Difficulty = byte(difficulty)
	if blocks, err := textBlocks(t, "difficulty dropitem group list"); err != nil {
		return rules, err
	} else if len(blocks) > 0 {
		groups, err := textBlocks(blocks[0], "group info")
		if err != nil || len(groups) <= int(difficulty) {
			return rules, fmt.Errorf("missing odyssey drop difficulty %d", difficulty)
		}
		ids, err := conquestGroupIDs(section(groups[difficulty], "[normal group index]"))
		if err != nil || len(ids) != 1 {
			return rules, fmt.Errorf("invalid odyssey equipment group")
		}
		rules.Group = ids[0]
	}
	d.MinimumFatigue, d.EntryFatigue = 1, uint16(fatigue)
	if hunt := section(t, "[hunt boss]"); len(hunt) != 0 {
		if len(hunt) != 2 || conquestUint(hunt[0]) == 0 || conquestUint(hunt[1]) != 1 {
			return rules, fmt.Errorf("invalid odyssey hunt")
		}
		rules.Hunt = conquestUint(hunt[0])
	}
	if gate := section(t, "[boss room entrance condition]"); len(gate) != 0 {
		pos := conquestPositions(section(t, "[boss map]"), 2)
		if len(pos) != 1 || len(gate) != 5 || gate[0].Text != "[hunt monster]" ||
			conquestUint(gate[1]) != 1 || conquestUint(gate[2]) == 0 || gate[3].Value != 0 || conquestUint(gate[4]) != 1 {
			return rules, fmt.Errorf("invalid odyssey boss entrance")
		}
		rules.Gate, rules.GateHunt = pos[0], conquestUint(gate[2])
	}
	grid := make(map[[2]byte]bool)
	rules.NonBlocking = make(map[uint32]map[uint16]bool)
	d.ClearMap = 0
	for _, r := range d.Rooms {
		pos := [2]byte{r.X, r.Y}
		grid[pos] = true
		for _, room := range append([]Room{r}, r.LayerRooms...) {
			scripted, err := odysseyNonBlocking(room)
			if err != nil {
				return rules, err
			}
			if len(scripted) > 0 {
				rules.NonBlocking[room.ID] = scripted
			}
			if rules.Hunt == 0 {
				if pos == d.Boss {
					d.ClearMap = room.ID
				}
				continue
			}
			for _, m := range room.Monsters {
				if m.Template != rules.Hunt {
					continue
				}
				if d.ClearMap != 0 && d.ClearMap != room.ID {
					return rules, fmt.Errorf("ambiguous odyssey hunt map")
				}
				d.ClearMap, d.Boss = room.ID, pos
			}
		}
	}
	if d.ClearMap == 0 {
		return rules, fmt.Errorf("odyssey objective %d missing from maps", rules.Hunt)
	}
	blocks, err := textBlocks(t, "warp map condition")
	if err != nil {
		return rules, err
	}
	var warps []ConquestWarp
	rules.Warps = make(map[ConquestWarp]bool)
	for _, block := range blocks {
		for len(block) > 0 {
			if len(block) < 6 || block[0].Text != "[source grid pos]" || block[3].Text != "[dest grid pos]" {
				return rules, fmt.Errorf("invalid odyssey warp")
			}
			from, to := conquestPositions(block[1:3], 2), conquestPositions(block[4:6], 2)
			if len(from) != 1 || len(to) != 1 {
				return rules, fmt.Errorf("invalid odyssey warp coordinates")
			}
			// Some scripts retain warps for a different maze variant. They
			// cannot add a destination outside this map specification.
			if grid[from[0]] && grid[to[0]] {
				edge := ConquestWarp{From: from[0], To: to[0]}
				warps = append(warps, edge)
				rules.Warps[edge] = true
			}
			block = block[6:]
		}
	}
	rules.Exits, err = conquestExits(*d, warps, conquestText(t, "greed"))
	return rules, err
}

// All Odyssey equipment groups currently use [smart drop item]. Their
// [item index] is a world-map preview icon, never a real inventory reward.
type OdysseyDrops struct {
	groups map[int32][]OrdinaryWeightedDrop
}

func LoadOdysseyDrops(a *pvf.Archive, g *Gameplay) (*OdysseyDrops, error) {
	if a == nil || g == nil || a.Snapshot().Checksum != g.Source.Checksum {
		return nil, fmt.Errorf("odyssey drop source mismatch")
	}
	data, err := a.Tokens("etc/dungeondroptablebygroup.etc")
	if err != nil {
		return nil, err
	}
	tables, err := textBlocks(data, "table")
	if err != nil {
		return nil, err
	}
	out := &OdysseyDrops{groups: make(map[int32][]OrdinaryWeightedDrop)}
	for _, table := range tables {
		key := section(table, "[group]")
		if len(key) != 1 || key[0].Type != 0 || key[0].Value <= 0 {
			continue
		}
		rows := section(table, "[smart drop item]")
		if len(rows) == 0 || len(rows)%2 != 0 {
			continue
		}
		var pool []OrdinaryWeightedDrop
		for ; len(rows) > 0; rows = rows[2:] {
			id, weight := conquestUint(rows[0]), conquestUint(rows[1])
			item, ok := g.Items[id]
			if !ok || item.ID != id || item.Stackable || weight == 0 {
				pool = nil
				break
			}
			pool = append(pool, OrdinaryWeightedDrop{Item: id, Weight: int64(weight)})
		}
		if len(pool) > 0 {
			out.groups[key[0].Value] = pool
		}
	}
	return out, nil
}

func (p *OdysseyDrops) Supports(group int32) bool {
	return group == 0 || p != nil && len(p.groups[group]) != 0
}

// The group supplies relative weights but no independent creation rate.
// Keep the regular monster equipment roll, substitute its successful draw,
// then process direct drops separately so fixed items are never replaced.
func (p *OdysseyDrops) Roll(g Gameplay, d Dungeon, maze OdysseyMaze, m Monster, rnd OrdinaryRandom) ([]OrdinaryReward, error) {
	if m.Team == 0 || hasSection(d.Source.Cells, "[disable drop item]") {
		return nil, nil
	}
	if maze.Group == 0 || p == nil {
		return g.RollMonsterRewardsInDungeonWithRandom(m, maze.Difficulty, !d.ExcludeGoldDrop, d, rnd)
	}
	if !p.Supports(maze.Group) {
		return nil, fmt.Errorf("missing odyssey equipment group %d", maze.Group)
	}
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	sources := g.DropSources
	g.DropSources = nil
	opts := OrdinaryOptions{IncludeItems: true, IncludeGold: !d.ExcludeGoldDrop, DungeonID: d.ID, DungeonLevel: byte(d.Basis)}
	rewards, err := g.RollOrdinary(m, maze.Difficulty, opts, rnd)
	if err != nil {
		return nil, err
	}
	for i, r := range rewards {
		if r.Item == 0 || g.Items[r.Item].Stackable {
			continue
		}
		item, err := ordinaryChoose(p.groups[maze.Group], rnd)
		if err != nil {
			return nil, err
		}
		rewards[i].Item = item
	}
	if sources != nil {
		err = g.rollOrdinaryDropSources(sources, m.Template, m.Level, maze.Difficulty, opts, rnd, &rewards)
	}
	return rewards, err
}
