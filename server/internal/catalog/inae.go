package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// These are the first three fixed locations in the normal Inae phase, in
// ascending location order. The authored default corridor (3,3) is not the
// entry chosen by Cn110InaeSceneRoutingR57.
func InaeStageOrder() [][2]byte {
	return [][2]byte{{3, 0}, {2, 6}, {4, 6}}
}

// ImportInaeStart projects the encounters placed by [place new object in].
// In the merged cache the dungeon and map index are present but the combat
// .map bodies are not. These actors are controlled by the raid object table
// rather than the static .map spawn lists. N29 needs their template, level
// and room-relative row only. No story map, NPC, or dummy is substituted.
func ImportInaeStart(a *pvf.Archive) (Dungeon, error) {
	const dungeon = 100004498
	fame, err := raidStartFame(a, 111, dungeon)
	if err != nil {
		return Dungeon{}, err
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return Dungeon{}, err
	}
	d, err := idx.combatDungeon(dungeon, "inae dusk war", fame)
	if err != nil {
		return Dungeon{}, err
	}
	if !d.NoExperience || !d.ExcludeGoldDrop {
		return Dungeon{}, fmt.Errorf("unexpected Inae rewards")
	}
	raid, err := ResolveScript(a, "contents/2025/inaeduskwar/etc/inaeduskwar.etc")
	if err != nil {
		return Dungeon{}, err
	}
	objects, err := ResolveScript(a, "contents/2025/inaeduskwar/etc/inaeduskwarobject.cos")
	if err != nil {
		return Dungeon{}, err
	}
	open := section(raid.Cells, "[init state]")
	if len(open) != 1 || open[0].Text != "open" || !raidStartNumber(raid.Cells, "[index]", dungeon) {
		return Dungeon{}, fmt.Errorf("unexpected initial Inae floor")
	}
	locations, err := textBlocks(raid.Cells, "location info")
	if err != nil {
		return Dungeon{}, err
	}
	entries, err := textBlocks(objects.Cells, "object")
	if err != nil {
		return Dungeon{}, err
	}
	order := InaeStageOrder()
	ids := section(raid.Cells, "[place new object in]")
	if len(ids) != len(order) {
		return Dungeon{}, fmt.Errorf("invalid initial Inae object count")
	}
	var rooms []Room
	for i, xy := range order {
		var found int
		for _, loc := range locations {
			if !raidStartNumber(loc, "[dungeon index]", dungeon) || !raidStartNumber(loc, "[location index]", i+1) {
				continue
			}
			pos := section(loc, "[location xy]")
			if len(pos) == 2 && pos[0].Type == 0 && pos[1].Type == 0 && pos[0].Value == int32(xy[0]) && pos[1].Value == int32(xy[1]) {
				found++
			}
		}
		if found != 1 {
			return Dungeon{}, fmt.Errorf("unknown Inae location %d", i+1)
		}
		var monster uint32
		for _, obj := range entries {
			name := section(obj, "[id]")
			if len(name) != 1 || name[0].Text == "" || name[0].Text != ids[i].Text {
				continue
			}
			op, template := section(obj, "[op]"), section(obj, "[monster index]")
			if monster != 0 || len(op) != 1 || op[0].Text != "fix" || !raidStartNumber(obj, "[ldx]", i+1) ||
				len(template) != 1 || template[0].Type != 0 || template[0].Value <= 0 {
				return Dungeon{}, fmt.Errorf("invalid Inae fixed object %s", ids[i].Text)
			}
			monster = uint32(template[0].Value)
		}
		if err := idx.monster(monster); err != nil {
			return Dungeon{}, err
		}
		for _, r := range d.Rooms {
			if [2]byte{r.X, r.Y} != xy {
				continue
			}
			if len(r.Layered) != 0 || idx.maps[r.ID] == "" {
				return Dungeon{}, fmt.Errorf("invalid Inae room %d", r.ID)
			}
			r.Source = objects
			r.Monsters = []Monster{{Template: monster, Level: byte(d.Basis), Team: 100, Rank: 3}}
			rooms = append(rooms, r)
		}
		if len(rooms) != i+1 {
			return Dungeon{}, fmt.Errorf("ambiguous Inae room %v", xy)
		}
	}
	d.Start, d.Rooms = order[0], rooms
	return d, nil
}

func raidStartNumber(s []pvf.Token, tag string, want int) bool {
	values := section(s, tag)
	return len(values) == 1 && values[0].Type == 0 && int(values[0].Value) == want
}
