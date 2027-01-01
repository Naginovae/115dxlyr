package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"
)

type AsrahanPrePos567 struct{ X, Y int }
type AsrahanPreCell567 struct {
	Pos   AsrahanPrePos567
	Maps  []uint32
	Doors byte
	Final bool
}
type AsrahanPreBoss567 struct {
	ID                           uint32
	Weather                      string
	Map, LinkedMap, Named, Final uint32
}
type AsrahanPreRule567 struct {
	Source                                                      string
	Dungeon                                                     uint32
	Levels, Fames                                               [2]int
	WeeklyEntries, WeeklyRewards, DeadlineSeconds, StartSeconds int
	Start, Final                                                AsrahanPrePos567
	Positions, Linked                                           []AsrahanPrePos567
	Cells                                                       []AsrahanPreCell567
	Bosses                                                      []AsrahanPreBoss567
	Beasts                                                      []uint32
	Rotation                                                    []string
	Rewards                                                     [2][]RaidReward
}
type AsrahanPreEncounter567 struct {
	Boss, Map, LinkedMap, Monster uint32
	Pos, Linked                   AsrahanPrePos567
	Memory                        byte
	Final                         bool
}
type AsrahanPrePlan567 struct {
	Source, Week string
	Mode         byte
	Seed         int64
	Encounters   []AsrahanPreEncounter567
	Beasts       []uint32
	Start        AsrahanPrePos567
}

func preInts567(c []pvf.Token, tag string, n int) ([]int, error) {
	x := section(c, tag)
	if len(x) != n {
		return nil, fmt.Errorf("invalid %s extent %d", tag, len(x))
	}
	out := make([]int, n)
	for i, t := range x {
		if t.Type != 0 {
			return nil, fmt.Errorf("noninteger %s", tag)
		}
		out[i] = int(t.Value)
	}
	return out, nil
}
func preOne567(c []pvf.Token, tag string) (int, error) {
	x, e := preInts567(c, tag, 1)
	if e != nil {
		return 0, e
	}
	return x[0], nil
}
func preText567(c []pvf.Token, tag string) (string, error) {
	x := section(c, tag)
	if len(x) != 1 || x[0].Type != 6 || x[0].Text == "" {
		return "", fmt.Errorf("invalid %s text", tag)
	}
	return x[0].Text, nil
}
func prePositions567(c []pvf.Token, tag string, n int) ([]AsrahanPrePos567, error) {
	x, e := preInts567(c, tag, n*2)
	if e != nil {
		return nil, e
	}
	out := make([]AsrahanPrePos567, n)
	for i := range out {
		out[i] = AsrahanPrePos567{x[2*i], x[2*i+1]}
	}
	return out, nil
}
func preHas567(m []uint32, id uint32) bool {
	for _, v := range m {
		if v == id {
			return true
		}
	}
	return false
}
func ImportAsrahanPreRule567(a *pvf.Archive) (AsrahanPreRule567, error) {
	var r AsrahanPreRule567
	if a == nil {
		return r, fmt.Errorf("missing source")
	}
	r.Source = a.Snapshot().Checksum
	cos, e := a.Tokens("contents/2024/asrahanpre/etc/asrahanpre.cos")
	if e != nil {
		return r, e
	}
	id, e := preOne567(cos, "[incount dungeon index]")
	if e != nil || id != 100003689 {
		return r, fmt.Errorf("invalid dungeon")
	}
	r.Dungeon = uint32(id)
	d, e := a.Tokens("contents/2024/asrahanpre/dungeon/100003689.dgn")
	if e != nil {
		return r, e
	}
	kind, e := preText567(d, "[dungeon type]")
	if e != nil || kind != "pre asrahan" {
		return r, fmt.Errorf("unexpected dungeon type")
	}
	lv, e := preOne567(d, "[minimum required level]")
	if e != nil || lv != 110 {
		return r, fmt.Errorf("unexpected level")
	}
	r.Levels = [2]int{lv, lv}
	// These mode thresholds are read from the exact same current antievil group
	// confirmed by the lobby source installer, not an old generic level.
	anti, e := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if e != nil {
		return r, e
	}
	groups, e := textBlocks(anti, "specific info")
	if e != nil {
		return r, e
	}
	for _, g := range groups {
		if n, e := preOne567(g, "[dungeon index]"); e != nil || n != id {
			continue
		}
		f := section(g, "[difficult]")
		if len(f) != 4 || f[0].Text != "normal" || f[2].Text != "expert" || f[1].Type != 0 || f[3].Type != 0 {
			return r, fmt.Errorf("invalid fame modes")
		}
		r.Fames = [2]int{int(f[1].Value), int(f[3].Value)}
	}
	if r.Fames != ([2]int{26633, 28528}) {
		return r, fmt.Errorf("wrong mode thresholds")
	}
	if r.WeeklyEntries, e = preOne567(cos, "[weekly max dungeon incount]"); e != nil || r.WeeklyEntries != 3 {
		return r, fmt.Errorf("wrong entry count")
	}
	if r.WeeklyRewards, e = preOne567(cos, "[weekly max reward count]"); e != nil || r.WeeklyRewards != 1 {
		return r, fmt.Errorf("wrong reward count")
	}
	if r.DeadlineSeconds, e = preOne567(cos, "[dungeon clear limit time]"); e != nil || r.DeadlineSeconds != 1800 {
		return r, fmt.Errorf("wrong time")
	}
	if r.StartSeconds, e = preOne567(cos, "[start time]"); e != nil || r.StartSeconds != 3 {
		return r, fmt.Errorf("wrong countdown")
	}
	if v, e := preOne567(cos, "[need fatigue]"); e != nil || v != 0 {
		return r, fmt.Errorf("wrong fatigue")
	}
	if r.Positions, e = prePositions567(cos, "[monster positions]", 5); e != nil {
		return r, e
	}
	if r.Linked, e = prePositions567(cos, "[linked positions]", 5); e != nil {
		return r, e
	}
	start, e := prePositions567(d, "[start map]", 1)
	if e != nil {
		return r, e
	}
	r.Start = start[0]
	final, e := prePositions567(d, "[boss map]", 1)
	if e != nil {
		return r, e
	}
	r.Final = final[0]
	if r.Start != (AsrahanPrePos567{2, 2}) || r.Final != (AsrahanPrePos567{2, 0}) {
		return r, fmt.Errorf("map origin mismatch")
	}
	size, e := preInts567(d, "[size]", 2)
	if e != nil {
		return r, e
	}
	gridText, e := preText567(d, "[greed]")
	if e != nil {
		return r, e
	}
	var grid []string
	for _, line := range strings.Split(gridText, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			grid = append(grid, s)
		}
	}
	if len(grid) != size[1] {
		return r, fmt.Errorf("wrong grid height")
	}
	for _, row := range grid {
		if len(row) != size[0]*2 {
			return r, fmt.Errorf("wrong width")
		}
	}
	maps, e := ordinaryIndexedPaths(a, "list/map.lst")
	if e != nil {
		return r, e
	}
	monsters, e := ordinaryIndexedPaths(a, "list/monster.lst")
	if e != nil {
		return r, e
	}
	seen := map[AsrahanPrePos567]bool{}
	cells := section(d, "[map specification]")
	for i := 0; i < len(cells); {
		typ := cells[i].Text
		i++
		if typ != "map" && typ != "boss" || i+2 >= len(cells) || cells[i].Type != 0 || cells[i+1].Type != 0 {
			return r, fmt.Errorf("invalid map cell")
		}
		p := AsrahanPrePos567{int(cells[i].Value), int(cells[i+1].Value)}
		i += 2
		if p.X < 0 || p.Y < 0 || p.X >= size[0] || p.Y >= size[1] || seen[p] {
			return r, fmt.Errorf("invalid map position")
		}
		seen[p] = true
		mask := grid[p.Y][2*p.X]
		if mask < 'A' || mask > 'P' || mask != grid[p.Y][2*p.X+1] {
			return r, fmt.Errorf("invalid doors")
		}
		c := AsrahanPreCell567{Pos: p, Doors: mask - 'A', Final: typ == "boss"}
		for i < len(cells) && cells[i].Type == 0 {
			m := uint32(cells[i].Value)
			i++
			if maps[m] == "" || preHas567(c.Maps, m) {
				return r, fmt.Errorf("invalid map candidate %d", m)
			}
			if _, e = a.Tokens(maps[m]); e != nil {
				return r, e
			}
			c.Maps = append(c.Maps, m)
		}
		if len(c.Maps) == 0 || c.Final != (p == r.Final) {
			return r, fmt.Errorf("invalid map candidate list")
		}
		r.Cells = append(r.Cells, c)
	}
	if len(r.Cells) < 11 || !seen[r.Start] || !seen[r.Final] {
		return r, fmt.Errorf("incomplete authored map")
	}
	for _, t := range section(cos, "[weekly beast list]") {
		if t.Type != 6 {
			return r, fmt.Errorf("invalid weather")
		}
		r.Rotation = append(r.Rotation, t.Text)
	}
	if len(r.Rotation) != 5 {
		return r, fmt.Errorf("missing weekly weather")
	}
	bb, e := textBlocks(cos, "monster info")
	if e != nil || len(bb) != 1 {
		return r, fmt.Errorf("missing bosses")
	}
	blocks, e := textBlocks(bb[0], "info")
	if e != nil {
		return r, e
	}
	for _, b := range blocks {
		k, e := preOne567(b, "[id]")
		if e != nil {
			return r, e
		}
		weather, e := preText567(b, "[type]")
		if e != nil {
			return r, e
		}
		m, e := preOne567(b, "[map index]")
		if e != nil {
			return r, e
		}
		link, e := preOne567(b, "[linked map index]")
		if e != nil {
			return r, e
		}
		actors, e := preInts567(b, "[monster index]", 2)
		if e != nil {
			return r, e
		}
		v := AsrahanPreBoss567{uint32(k), weather, uint32(m), uint32(link), uint32(actors[0]), uint32(actors[1])}
		if maps[v.Map] == "" || maps[v.LinkedMap] == "" || monsters[v.Named] == "" || monsters[v.Final] == "" {
			return r, fmt.Errorf("unresolved boss identity")
		}
		for _, mid := range []uint32{v.Named, v.Final} {
			if _, e = a.Tokens(monsters[mid]); e != nil {
				return r, e
			}
		}
		source, e := ResolveScript(a, maps[v.Map])
		if e != nil {
			return r, e
		}
		actorsLive, e := projectMonsters(source, 110)
		if e != nil || len(actorsLive) != 2 {
			return r, fmt.Errorf("unexpected actual boss room actors")
		}
		named, finalActor := false, false
		for _, m := range actorsLive {
			if m.Template == v.Named && m.Rank == 0 {
				named = true
			}
			if m.Template == v.Final && m.Rank == 3 {
				finalActor = true
			}
		}
		if !named || !finalActor {
			return r, fmt.Errorf("boss map actor rank mismatch")
		}
		r.Bosses = append(r.Bosses, v)
	}
	bb, e = textBlocks(cos, "natural beast info")
	if e != nil || len(bb) != 1 {
		return r, fmt.Errorf("missing beasts")
	}
	blocks, e = textBlocks(bb[0], "info")
	if e != nil {
		return r, e
	}
	for _, b := range blocks {
		id, e := preOne567(b, "[id]")
		if e != nil {
			return r, e
		}
		if preHas567(r.Beasts, uint32(id)) {
			return r, fmt.Errorf("duplicate beast")
		}
		r.Beasts = append(r.Beasts, uint32(id))
	}
	if len(r.Bosses) != 5 || len(r.Beasts) != 5 {
		return r, fmt.Errorf("missing source identities")
	}
	rewards, e := a.Tokens("etc/dungeonspecialreward.etc")
	if e != nil {
		return r, e
	}
	bb, e = textBlocks(rewards, "dungeon special reward add")
	if e != nil || len(bb) != 1 {
		return r, fmt.Errorf("reward root")
	}
	blocks, e = textBlocks(bb[0], "dungeon")
	if e != nil {
		return r, e
	}
	idx, e := newRaidRewardIndex(a)
	if e != nil {
		return r, e
	}
	for _, b := range blocks {
		if len(b) < 4 || b[0].Value != id32(id) {
			continue
		}
		// Exact current target header: no representative, no aliases, enabled.
		if b[1].Value != 0 || b[2].Value != -1 || b[3].Value != 1 {
			return r, fmt.Errorf("unexpected Asrahan reward header")
		}
		for b = b[4:]; len(b) > 0; {
			if len(b) < 8 || b[2].Value != -1 {
				return r, fmt.Errorf("unexpected reward root format")
			}
			recipe, kind, mode, sub, weight, count := uint32(b[0].Value), b[1].Value, b[3].Value, b[4].Value, b[5].Value, b[7].Value
			skip := 8
			if kind == 1 || kind == 1001 {
				skip = 9
			}
			if len(b) < skip {
				return r, fmt.Errorf("short reward root")
			}
			b = b[skip:]
			if kind != 0 || sub != 1 || weight <= 0 {
				continue
			}
			if mode < 0 || mode > 1 || count != 1 {
				return r, fmt.Errorf("unexpected reward mode")
			}
			draws, e := idx.recipe(recipe)
			if e != nil {
				return r, fmt.Errorf("asrahan reward %d: %w", recipe, e)
			}
			r.Rewards[mode] = append(r.Rewards[mode], RaidReward{Group: "party_card", Recipe: recipe, Weight: uint32(weight), draws: draws})
		}
	}
	for _, pool := range r.Rewards {
		var sum uint64
		for _, v := range pool {
			sum += uint64(v.Weight)
		}
		if sum != 1000000 {
			return r, fmt.Errorf("incomplete Asrahan normal root pool %d", sum)
		}
	}
	return r, nil
}
func id32(v int) int32 { return int32(v) }
func AsrahanPreWeek567(now time.Time) string {
	t := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	return t.AddDate(0, 0, -((int(t.Weekday()-time.Thursday) + 7) % 7)).Format("2006-01-02")
}
func (r AsrahanPreRule567) Plan(mode byte, week string, seed int64) (AsrahanPrePlan567, error) {
	p := AsrahanPrePlan567{Source: r.Source, Week: week, Mode: mode, Seed: seed, Start: r.Start}
	t, e := time.Parse("2006-01-02", week)
	if e != nil || t.Weekday() != time.Thursday || mode > 1 || len(r.Bosses) != 5 || len(r.Rotation) != 5 || len(r.Beasts) != 5 {
		return p, fmt.Errorf("invalid Asrahan plan identity")
	}
	epoch, _ := time.Parse("2006-01-02", "2026-10-01")
	n := int(t.Sub(epoch).Hours() / 168)
	weather := r.Rotation[(n%5+5)%5]
	var final AsrahanPreBoss567
	var others []AsrahanPreBoss567
	for _, b := range r.Bosses {
		if b.Weather == weather {
			final = b
		} else {
			others = append(others, b)
		}
	}
	if final.ID == 0 || len(others) != 4 {
		return p, fmt.Errorf("rotation mismatch")
	}
	sort.Slice(others, func(i, j int) bool { return others[i].ID < others[j].ID })
	rng := rand.New(rand.NewSource(seed))
	rng.Shuffle(4, func(i, j int) { others[i], others[j] = others[j], others[i] })
	memories := []byte{1, 2, 3, 4}
	rng.Shuffle(4, func(i, j int) { memories[i], memories[j] = memories[j], memories[i] })
	beasts := append([]uint32(nil), r.Beasts...)
	sort.Slice(beasts, func(i, j int) bool { return beasts[i] < beasts[j] })
	rng.Shuffle(5, func(i, j int) { beasts[i], beasts[j] = beasts[j], beasts[i] })
	p.Beasts = beasts[:3]
	at := 0
	for i, pos := range r.Positions {
		b := final
		memory := byte(0)
		isFinal := pos == r.Final
		if !isFinal {
			b = others[at]
			memory = memories[at]
			at++
		}
		v := AsrahanPreEncounter567{Boss: b.ID, Map: b.Map, LinkedMap: b.LinkedMap, Monster: b.Named, Pos: pos, Linked: r.Linked[i], Memory: memory, Final: isFinal}
		if isFinal {
			v.Monster = b.Final
		}
		for _, loc := range []struct {
			pos AsrahanPrePos567
			id  uint32
		}{{v.Pos, v.Map}, {v.Linked, v.LinkedMap}} {
			found := false
			for _, c := range r.Cells {
				if c.Pos == loc.pos && preHas567(c.Maps, loc.id) {
					found = true
					break
				}
			}
			if !found {
				return p, fmt.Errorf("unproven map placement")
			}
		}
		p.Encounters = append(p.Encounters, v)
	}
	return p, nil
}

func (r AsrahanPreRule567) MapAt(p AsrahanPrePlan567, pos AsrahanPrePos567) (uint32, bool) {
	if p.Source != r.Source {
		return 0, false
	}
	for _, e := range p.Encounters {
		if e.Pos == pos {
			return e.Map, true
		}
		if e.Linked == pos {
			return e.LinkedMap, true
		}
	}
	for _, c := range r.Cells {
		if c.Pos == pos && len(c.Maps) == 1 {
			return c.Maps[0], true
		}
	}
	return 0, false
}
func (r AsrahanPreRule567) Adjacent(from, to AsrahanPrePos567) bool {
	dx, dy := to.X-from.X, to.Y-from.Y
	var out, in byte
	switch {
	case dx == 1 && dy == 0:
		out, in = 1, 4
	case dx == -1 && dy == 0:
		out, in = 4, 1
	case dx == 0 && dy == -1:
		out, in = 2, 8
	case dx == 0 && dy == 1:
		out, in = 8, 2
	default:
		return false
	}
	var a, b byte
	for _, c := range r.Cells {
		if c.Pos == from {
			a = c.Doors
		}
		if c.Pos == to {
			b = c.Doors
		}
	}
	return a&out != 0 && b&in != 0
}
