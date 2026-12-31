package catalog

import (
	"fmt"
	"slices"

	"dnflocal/internal/pvf"
)

// Phases use the 1-based [grid phase] labels. Grid IDs, presets (in file
// order) and node IDs start at zero. Hidden nodes keep their real type.
type Destiny3Node struct {
	Type, Waves, MapPhase int
	Hidden                bool
	Next                  []int
	WaveIDs               []uint32 // candidates, not a sequence of mandatory kills
}

type destiny3Grid struct {
	phases  [5]bool
	presets [][]Destiny3Node
}

type destiny3PhaseNode struct {
	mapPhase int
	waves    []uint32
}

type Destiny3Grids struct {
	grids [10]destiny3Grid
	phase [5][8]destiny3PhaseNode
	boss  map[uint32]uint32 // [boss wave] -> its single monster template
}

func (g *Destiny3Grids) Node(phase, grid, preset, node int) (Destiny3Node, bool) {
	if g == nil || phase < 1 || phase > len(g.phase) || grid < 0 || grid >= len(g.grids) {
		return Destiny3Node{}, false
	}
	b := &g.grids[grid]
	if !b.phases[phase-1] || preset < 0 || preset >= len(b.presets) || node < 0 || node >= len(b.presets[preset]) {
		return Destiny3Node{}, false
	}
	n := b.presets[preset][node]
	k := g.phase[phase-1][n.Type]
	n.MapPhase = k.mapPhase
	n.WaveIDs = slices.Clone(k.waves)
	n.Next = slices.Clone(n.Next)
	return n, true
}

func (g *Destiny3Grids) CanMove(phase, grid, preset, from, to int) bool {
	n, ok := g.Node(phase, grid, preset, from)
	return ok && slices.Contains(n.Next, to)
}

// Boss verifies a phase's terminal node and spawn. Callers must also verify
// the path taken in this run and the actual death before committing a clear.
func (g *Destiny3Grids) Boss(phase, grid, preset, node int, wave, monster uint32) bool {
	n, ok := g.Node(phase, grid, preset, node)
	return ok && n.Type == 3 && len(n.Next) == 0 && monster != 0 &&
		slices.Contains(n.WaveIDs, wave) && g.boss[wave] == monster
}

// ImportDestiny3Grids follows the ten scripts selected by the 2026 event.
// The same export also contains grid1..grid5, which the event never selects.
func ImportDestiny3Grids(a *pvf.Archive) (*Destiny3Grids, error) {
	if a == nil {
		return nil, fmt.Errorf("missing destiny III archive")
	}
	event, err := a.Tokens(destiny3TownRoot + "/decisionsuntodestiny2.evt")
	if err != nil {
		return nil, err
	}
	spawn, err := a.Tokens(destiny3TownRoot + "/etc/decisionsuntodestinyspawnsystem.etc")
	if err != nil {
		return nil, err
	}
	g := &Destiny3Grids{}
	if err := g.readPhases(event, spawn); err != nil {
		return nil, err
	}
	index, err := textSingleBlock(event, "grid preset script list")
	if err != nil {
		return nil, err
	}
	rows, err := ParseIndex(index)
	if err != nil || len(rows) != len(g.grids) {
		return nil, fmt.Errorf("invalid destiny III grid index")
	}
	for _, row := range rows {
		if row.ID >= uint32(len(g.grids)) || row.Path != fmt.Sprintf("%s/grid/grid%d%d.evt", destiny3TownRoot, row.ID/2+1, row.ID%2+1) {
			return nil, fmt.Errorf("unexpected destiny III grid %d: %s", row.ID, row.Path)
		}
		cells, err := a.Tokens(row.Path)
		if err != nil {
			return nil, err
		}
		if err := g.grids[row.ID].read(cells); err != nil {
			return nil, fmt.Errorf("destiny III grid %d: %w", row.ID, err)
		}
	}
	return g, nil
}

func (b *destiny3Grid) read(cells []pvf.Token) error {
	phases, err := textSingleBlock(cells, "grid phase")
	if err != nil || len(phases) == 0 {
		return fmt.Errorf("missing phases")
	}
	for _, p := range phases {
		if p.Type != 0 || p.Value < 1 || p.Value > int32(len(b.phases)) || b.phases[p.Value-1] {
			return fmt.Errorf("invalid phase %d", p.Value)
		}
		b.phases[p.Value-1] = true
	}
	info, err := textSingleBlock(cells, "grid preset info")
	if err != nil {
		return err
	}
	edges, err := destiny3Edges(info)
	if err != nil {
		return err
	}
	presets, err := textBlocks(cells, "node preset")
	if err != nil || len(presets) != 5 {
		return fmt.Errorf("invalid node preset count")
	}
	for i, p := range presets {
		nodes, err := textBlocks(p, "node")
		if err != nil || len(nodes) != len(edges) {
			return fmt.Errorf("invalid node list in preset %d", i)
		}
		layout := make([]Destiny3Node, len(nodes))
		for id, c := range nodes {
			n, err := destiny3Node(c, id, len(nodes)-1)
			if err != nil {
				return fmt.Errorf("preset %d node %d: %w", i, id, err)
			}
			n.Next = edges[id]
			layout[id] = n
		}
		b.presets = append(b.presets, layout)
	}
	return nil
}

// Each row is (node ID, successor count, successor IDs...). The active
// boards number reachable nodes in forward order, with one terminal row.
func destiny3Edges(cells []pvf.Token) ([][]int, error) {
	values, err := textBlockInts(cells)
	if err != nil {
		return nil, err
	}
	var edges [][]int
	for len(values) > 0 {
		id := len(edges)
		if len(values) < 2 || int(values[0]) != id || values[1] < 0 || int(values[1]) > len(values)-2 {
			return nil, fmt.Errorf("invalid successor row %d", id)
		}
		size := int(values[1])
		next := make([]int, 0, size)
		for _, v := range values[2 : 2+size] {
			if int(v) <= id || slices.Contains(next, int(v)) {
				return nil, fmt.Errorf("invalid edge %d -> %d", id, v)
			}
			next = append(next, int(v))
		}
		edges = append(edges, next)
		values = values[2+size:]
	}
	if len(edges) < 2 {
		return nil, fmt.Errorf("incomplete grid")
	}
	reached := make([]bool, len(edges))
	reached[0] = true
	for id, next := range edges {
		if !reached[id] || (len(next) == 0) != (id == len(edges)-1) {
			return nil, fmt.Errorf("unreachable node or misplaced terminal %d", id)
		}
		for _, to := range next {
			if to >= len(edges) {
				return nil, fmt.Errorf("missing target %d", to)
			}
			reached[to] = true
		}
	}
	return edges, nil
}

func destiny3Node(c []pvf.Token, id, last int) (Destiny3Node, error) {
	var n Destiny3Node
	kind := sectionCells(c, "[type]")
	if !roadInts(sectionCells(c, "[id]"), int32(id)) || len(kind) != 1 || kind[0].Type != 0 ||
		kind[0].Value < 1 || kind[0].Value > 7 {
		return n, fmt.Errorf("invalid id or type")
	}
	n.Type = int(kind[0].Value)
	n.Hidden = hasSection(c, "[hide]")
	if (id == 0) != (n.Type == 1) || (id == last) != (n.Type == 3) {
		return n, fmt.Errorf("misplaced start or boss")
	}
	if n.Type != 1 {
		waves := sectionCells(c, "[default wave count]")
		if len(waves) != 1 || waves[0].Type != 0 || waves[0].Value <= 0 ||
			(n.Type == 2 && waves[0].Value != 3) || (n.Type != 2 && waves[0].Value != 1) {
			return n, fmt.Errorf("invalid default wave count")
		}
		n.Waves = int(waves[0].Value)
	} else if hasSection(c, "[default wave count]") {
		return n, fmt.Errorf("unexpected start wave")
	}
	if n.Type == 7 {
		// Treasure is the sole fixed spawn in the referenced layouts.
		fixed, err := textSingleBlock(c, "fixed phase spawn")
		if err != nil || !roadInts(fixed, 0, 1, 57, 1, 1, 57, 2, 1, 57, 3, 1, 57, 4, 1, 57) {
			return n, fmt.Errorf("invalid treasure wave")
		}
	} else if hasSection(c, "[fixed phase spawn]") {
		return n, fmt.Errorf("unexpected fixed spawn")
	}
	return n, nil
}

func (g *Destiny3Grids) readPhases(event, spawn []pvf.Token) error {
	phases, err := textBlocks(event, "phase")
	if err != nil || len(phases) != len(g.phase) || !roadInts(sectionCells(event, "[default map phase]"), 0) {
		return fmt.Errorf("invalid destiny III phases")
	}
	if !roadInts(sectionCells(spawn, "[next wave monster all kill]"), 1) {
		return fmt.Errorf("unsupported destiny III wave progression")
	}
	blocks, err := textBlocks(spawn, "wave")
	if err != nil {
		return err
	}
	waves := make(map[uint32][]pvf.Token)
	for _, c := range blocks {
		if len(c) == 0 || c[0].Type != 0 || c[0].Value <= 0 || waves[uint32(c[0].Value)] != nil {
			return fmt.Errorf("invalid or duplicate destiny III wave")
		}
		waves[uint32(c[0].Value)] = c
	}
	if !roadInts(sectionCells(waves[57], "[monster]"), 407005363, 1, 1) || hasSection(waves[57], "[boss wave]") {
		return fmt.Errorf("invalid destiny III treasure spawn")
	}
	g.boss = make(map[uint32]uint32)
	// The event's five phase pools enumerate waves 1..56 in order.
	// Later boss-tagged waves (62..82) are not part of these grids.
	next := uint32(1)
	for i, p := range phases {
		maps, err := textSingleBlock(p, "map phase list")
		first := int32(2 + 3*i)
		if err != nil || !roadInts(maps, 2, first, 3, first+2, 4, first+1, 5, 17, 6, 1, 7, 18) {
			return fmt.Errorf("invalid destiny III phase %d map list", i+1)
		}
		for j := 0; j < len(maps); j += 2 {
			g.phase[i][maps[j].Value].mapPhase = int(maps[j+1].Value)
		}
		g.phase[i][7].waves = []uint32{57}
		for _, pool := range []struct {
			name string
			kind int
		}{{"normal", 2}, {"named", 4}, {"boss", 3}} {
			cells, err := textSingleBlock(p, pool.name)
			if err != nil || len(cells) == 0 {
				return fmt.Errorf("missing destiny III phase %d %s waves", i+1, pool.name)
			}
			k := &g.phase[i][pool.kind]
			for _, v := range cells {
				c := waves[next]
				if v.Type != 0 || uint32(v.Value) != next || !hasSection(c, "[monster]") ||
					hasSection(c, "[boss wave]") != (pool.kind == 3) {
					return fmt.Errorf("invalid destiny III phase %d %s wave %d", i+1, pool.name, next)
				}
				if pool.kind == 3 {
					m := sectionCells(c, "[monster]")
					if len(m) != 3 || m[0].Type != 0 || m[0].Value <= 0 || !roadInts(m[1:], 1, 135) {
						return fmt.Errorf("invalid destiny III boss spawn %d", next)
					}
					g.boss[next] = uint32(m[0].Value)
				}
				k.waves = append(k.waves, next)
				next++
			}
		}
	}
	if next != 57 {
		return fmt.Errorf("incomplete destiny III phase spawns")
	}
	return nil
}
