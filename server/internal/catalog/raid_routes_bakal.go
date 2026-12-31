package catalog

import "dnflocal/internal/pvf"

type raidPlacement struct {
	xy       []pvf.Token
	template uint32
}

func sameRaidPoint(a, b []pvf.Token) bool {
	return len(a) == 2 && len(b) == 2 && a[0].Type == 0 && a[1].Type == 0 && b[0].Type == 0 && b[1].Type == 0 &&
		a[0].Value == b[0].Value && a[1].Value == b[1].Value
}

type bakalLocations struct {
	points [][]pvf.Token
	actors map[string]uint32
	random map[int32][]string
	visits map[uint32]int
}

func loadBakalLocations(cells []pvf.Token, objects [][]pvf.Token) (bakalLocations, error) {
	b := bakalLocations{actors: map[string]uint32{}, random: map[int32][]string{}, visits: map[uint32]int{}}
	points, err := textBlocks(cells, "location info")
	if err != nil {
		return b, err
	}
	b.points = points
	for _, obj := range objects {
		name, num := section(obj, "[monster type]"), section(obj, "[monster index]")
		if len(name) == 1 && len(num) == 1 && num[0].Type == 0 && num[0].Value > 0 {
			b.actors[name[0].Text] = uint32(num[0].Value)
		}
	}
	// The moving patrols spawn at a specific location before marching
	// across the road. Use that starting location for the solo fight.
	for _, row := range sectionCellGroups(cells, "[CREATE RANDOM MONSTER]") {
		if len(row) < 3 || row[0].Type != 0 || len(row)%2 == 0 {
			continue
		}
		for i := 1; i+1 < len(row); i += 2 {
			if row[i+1].Type == 0 && row[i+1].Value > 0 {
				b.random[row[0].Value] = append(b.random[row[0].Value], row[i].Text)
			}
		}
	}
	return b, nil
}

// Match the map and the raid's allowed actors to the dungeon preload.
// Fixed bosses (preload flag zero) take priority over visiting patrols.
func (b bakalLocations) choose(id uint32, d Script) raidPlacement {
	boss := section(d.Cells, "[boss map]")
	preload := section(d.Cells, "[preload monster]")
	var result raidPlacement
	for _, loc := range b.points {
		if !raidStartNumber(loc, "[dungeon index]", int(id)) {
			continue
		}
		key := section(loc, "[location index]")
		if len(key) != 1 || key[0].Type != 0 {
			continue
		}
		xy := section(loc, "[location xy]")
		if alt := section(loc, "[location specific xy]"); len(alt) == 2 {
			xy = alt
		}
		options := b.random[key[0].Value]
		if len(options) == 0 {
			if !sameRaidPoint(xy, boss) {
				continue
			}
			for _, name := range section(loc, "[creatable monster]") {
				options = append(options, name.Text)
			}
		}
		for _, name := range options {
			actor := b.actors[name]
			if actor == 0 {
				continue
			}
			for i := 0; i+1 < len(preload); i += 2 {
				if preload[i].Type != 0 || uint32(preload[i].Value) != actor || preload[i+1].Type != 0 {
					continue
				}
				if preload[i+1].Value == 0 {
					return raidPlacement{xy, actor}
				}
				if result.template == 0 || b.visits[actor] < b.visits[result.template] {
					result = raidPlacement{xy, actor}
				}
			}
		}
	}
	if result.template != 0 {
		b.visits[result.template]++
	}
	return result
}
