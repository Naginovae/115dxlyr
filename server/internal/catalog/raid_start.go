package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// A channel's fame row may be keyed by its directory dungeon rather than by
// an individual combat stage. Use the row registered to this channel only.
func raidStartFame(a *pvf.Archive, channel, directory int64) (uint32, error) {
	s, err := ResolveScript(a, "etc/dungeonetc/antievilinfo.etc")
	if err != nil {
		return 0, err
	}
	groups, err := textBlocks(s.Cells, "specific info")
	if err != nil {
		return 0, err
	}
	var result uint32
	for _, g := range groups {
		id, _, valid := ordinarySingleInt(g, "[dungeon index]")
		kind, _, validKind := ordinarySingleInt(g, "[channel kind]")
		if !valid || !validKind || id != directory || kind != channel {
			continue
		}
		fame, _, valid := ordinarySingleInt(g, "[channel enter min fame]")
		if !valid || fame < 1 || result != 0 {
			return 0, fmt.Errorf("ambiguous channel %d admission fame", channel)
		}
		result = uint32(fame)
	}
	if result == 0 {
		return 0, fmt.Errorf("missing channel %d admission fame", channel)
	}
	return result, nil
}

type raidStartIndex struct {
	archive                  *pvf.Archive
	dungeons, maps, monsters map[uint32]string
}

func loadRaidStartIndex(a *pvf.Archive) (raidStartIndex, error) {
	idx := raidStartIndex{archive: a}
	for path, dest := range map[string]*map[uint32]string{
		"list/dungeon.lst": &idx.dungeons, "list/map.lst": &idx.maps, "list/monster.lst": &idx.monsters,
	} {
		values, err := ordinaryIndexedPaths(a, path)
		if err != nil {
			return raidStartIndex{}, err
		}
		*dest = values
	}
	return idx, nil
}

func (idx raidStartIndex) combatDungeon(id uint32, kind string, fame uint32) (Dungeon, error) {
	if idx.dungeons[id] == "" {
		return Dungeon{}, fmt.Errorf("raid dungeon %d absent", id)
	}
	s, err := ResolveScript(idx.archive, idx.dungeons[id])
	if err != nil {
		return Dungeon{}, err
	}
	types := section(s.Cells, "[dungeon type]")
	level, _, ok := ordinarySingleInt(s.Cells, "[minimum required level]")
	if len(types) != 1 || types[0].Text != kind || !ok || level < 1 || level > 255 ||
		len(sectionCellGroups(s.Cells, "[maze info]")) != 1 || !hasSection(s.Cells, "[disable clear reward]") {
		return Dungeon{}, fmt.Errorf("unexpected raid %d dungeon rules", id)
	}
	d, err := projectMaze(id, s, false)
	if err != nil {
		return Dungeon{}, err
	}
	if !d.NoFatigue || d.Basis > 255 {
		return Dungeon{}, fmt.Errorf("unsupported raid %d entry rules", id)
	}
	d.MinimumLevel, d.MinimumFame = uint32(level), fame
	return d, nil
}

func (idx raidStartIndex) monster(id uint32) error {
	if idx.monsters[id] == "" {
		return fmt.Errorf("missing raid monster %d", id)
	}
	_, err := ResolveScript(idx.archive, idx.monsters[id])
	return err
}
