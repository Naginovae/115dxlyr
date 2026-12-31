package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// A solo stage runs one authored encounter. The local server owns progression,
// not the client's map selector. Never accept a client-supplied map or actor.
func (idx raidStartIndex) soloEncounter(id uint32, kind string, xy *[2]byte, actor uint32, level, fame uint32) (Dungeon, error) {
	var zero Dungeon
	s, err := ResolveScript(idx.archive, idx.dungeons[id])
	if err != nil {
		return zero, err
	}
	types := section(s.Cells, "[dungeon type]")
	if len(types) != 1 || (kind != "" && types[0].Text != kind) {
		return zero, fmt.Errorf("unexpected dungeon type in %d", id)
	}
	basis := section(s.Cells, "[basis level]")
	if len(basis) != 1 || basis[0].Type != 0 || basis[0].Value < 1 || basis[0].Value > 255 {
		return zero, fmt.Errorf("invalid level for %d", id)
	}
	if b := section(s.Cells, "[minimum required level]"); len(b) == 1 && b[0].Value > 0 {
		level = max(level, uint32(b[0].Value))
	}
	start := section(s.Cells, "[start map]")
	spec := section(s.Cells, "[map specification]")
	type choice struct {
		room  Room
		grade int
	}
	var best choice
	for len(spec) >= 4 {
		rec := spec[:4]
		spec = spec[4:]
		if rec[1].Type != 0 || rec[2].Type != 0 || rec[3].Type != 0 || rec[1].Value < 0 || rec[1].Value > 254 || rec[2].Value < 0 || rec[2].Value > 254 {
			continue
		}
		room := Room{ID: uint32(rec[3].Value), X: byte(rec[1].Value), Y: byte(rec[2].Value)}
		if idx.maps[room.ID] == "" || xy != nil && *xy != [2]byte{room.X, room.Y} {
			continue
		}
		initial := len(start) >= 2 && start[0].Value == rec[1].Value && start[1].Value == rec[2].Value
		grade := 0
		source, e := ResolveScript(idx.archive, idx.maps[room.ID])
		if e == nil {
			room.Source = source
			for j := 0; j < len(section(source.Cells, "[monster]")); j += 8 {
				row := section(source.Cells, "[monster]")[j:]
				if len(row) < 8 || row[0].Type != 0 || row[0].Value <= 0 {
					break
				}
				if actor != 0 && uint32(row[0].Value) != actor {
					continue
				}
				room.Monsters = []Monster{{Template: uint32(row[0].Value), Level: byte(basis[0].Value), Rank: 3, Team: 100}}
				grade = 3
				break
			}
		}
		if initial {
			grade++
		}
		if len(room.Monsters) == 0 {
			if actor == 0 || !(initial || xy != nil) {
				continue
			}
			// Some dynamic bosses are authored in the legion or raid object table.
			room.Monsters = []Monster{{Template: actor, Level: byte(basis[0].Value), Rank: 3, Team: 100}}
			if e != nil {
				room.Source = s
			}
			grade = 2
		}
		if grade > best.grade {
			best = choice{room, grade}
		}
	}
	r := best.room
	if len(r.Monsters) == 0 {
		return zero, fmt.Errorf("no verified encounter in dungeon %d (actor %d)", id, actor)
	}
	if err = idx.monster(r.Monsters[0].Template); err != nil {
		return zero, fmt.Errorf("dungeon %d: %w", id, err)
	}
	at := [2]byte{r.X, r.Y}
	return Dungeon{ID: id, Source: s, Start: at, Boss: at, Basis: basis[0].Value, NoExperience: true, NoFatigue: true, ExcludeGoldDrop: true, MinimumLevel: level, MinimumFame: fame, Rooms: []Room{r}}, nil
}

func ImportSoloRaidTail(a *pvf.Archive, raid byte, fame uint32) ([]Dungeon, error) {
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, err
	}
	var ids []uint32
	var kind string
	switch raid {
	case 14:
		kind = "delezie raid"
		// Finish both seed encounters and first-phase bosses before manifestations
		// of malice, the three Delezie variants, tainted blood and the final boss.
		ids = []uint32{100004616, 100004617, 100004609, 100004608, 100004605, 100004606, 100004607, 100004601, 100004602, 100004603, 100004600, 100004604}
	case 15:
		kind = "michaela raid object"
		// The waiting room and the chosen phase-one point are handled separately.
		ids = []uint32{100005137, 100005138, 100005139, 100005140, 100005141, 100005142, 100005143, 100005144, 100005145, 100005146, 100005147, 100005148, 100005149, 100005153, 100005154, 100005155, 100005157, 100005158, 100005156}
	default:
		return nil, fmt.Errorf("unknown local route %d", raid)
	}
	var out []Dungeon
	for _, id := range ids {
		var actor uint32
		if id == 100005153 {
			// The Uriel phase-two map is indexed but has no static body.
			// Check the dungeon's own kill and clear rules at its entrance.
			s, e := ResolveScript(a, idx.dungeons[id])
			if e != nil {
				return nil, e
			}
			hunt, kill := section(s.Cells, "[hunt boss]"), section(s.Cells, "[kill monster]")
			if !sameRaidPoint(section(s.Cells, "[start map]"), section(s.Cells, "[boss map]")) ||
				len(hunt) != 2 || len(kill) != 2 || hunt[0].Type != 0 || hunt[0].Value <= 0 || hunt[1].Value != 1 ||
				kill[0].Value != 1 || kill[1].Value != hunt[0].Value {
				return nil, fmt.Errorf("unconfirmed Uriel phase-two encounter")
			}
			actor = uint32(hunt[0].Value)
		}
		d, e := idx.soloEncounter(id, kind, nil, actor, 115, fame)
		if e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, nil
}

func ImportInaeRoute(a *pvf.Archive) ([]Dungeon, error) {
	first, err := ImportInaeStart(a)
	if err != nil {
		return nil, err
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, err
	}
	f, err := ResolveScript(a, "contents/2025/inaeduskwar/etc/inaeduskwar.etc")
	if err != nil {
		return nil, err
	}
	locations, err := textBlocks(f.Cells, "location info")
	if err != nil {
		return nil, err
	}
	o, err := ResolveScript(a, "contents/2025/inaeduskwar/etc/inaeduskwarobject.cos")
	if err != nil {
		return nil, err
	}
	objects, err := textBlocks(o.Cells, "object")
	if err != nil {
		return nil, err
	}
	var out []Dungeon
	for _, r := range first.Rooms {
		d := first
		d.Rooms = []Room{r}
		d.Start = [2]byte{r.X, r.Y}
		d.Boss = d.Start
		out = append(out, d)
	}
	// Use one of the two permitted Piper presets. Location 11 is the scripted
	// Stathmos encounter. The lower floor is unlocked by clearing the upper one.
	for _, p := range []struct {
		name string
		loc  int
	}{{"mahnarval", 4}, {"lundior", 5}, {"piper", 6}, {"stathmos", 11}, {"juris", 24}, {"despair", 25}, {"deception", 26}, {"vanity", 27}} {
		var id, actor uint32
		var xy [2]byte
		for _, block := range locations {
			if !raidStartNumber(block, "[location index]", p.loc) {
				continue
			}
			at, room := section(block, "[location xy]"), section(block, "[dungeon index]")
			if len(at) == 2 && len(room) == 1 {
				xy = [2]byte{byte(at[0].Value), byte(at[1].Value)}
				id = uint32(room[0].Value)
			}
		}
		for _, block := range objects {
			name, mon := section(block, "[id]"), section(block, "[monster index]")
			if len(name) == 1 && name[0].Text == p.name && len(mon) == 1 {
				actor = uint32(mon[0].Value)
			}
		}
		if id == 0 || actor == 0 {
			return nil, fmt.Errorf("missing Inae object %s", p.name)
		}
		d, err := idx.soloEncounter(id, "inae dusk war", &xy, actor, 115, first.MinimumFame)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}
