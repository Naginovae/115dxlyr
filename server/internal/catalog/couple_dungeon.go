package catalog

import (
	"crypto/sha256"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

const CoupleDungeonID uint32 = 3541
const CoupleMapID uint32 = 25294
const coupleMapPath = "map/chn_wedding_couple_dungeon/chn_wedding_couple_01.map"
const coupleMapSHA = "bfcf4866de61e89034643408c59d54719dd7d2a1e9ee7f243ae2046dacecd8c7"
const coupleDungeonCacheSHA = "0f1ba386712246a073d7513a8244b5d6eedbca8d28b7dded4f73185dfb9064ef"
const coupleDungeonSHA = "ebc3f128f1e5d7c032eef9ed13a2be41b66c998bb2732bc3f82379c07b8957fb"

func ImportCoupleDungeon(a *pvf.Archive) (Dungeon, error) {
	if a == nil {
		return Dungeon{}, fmt.Errorf("missing couple dungeon source")
	}
	ids, e := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if e != nil {
		return Dungeon{}, e
	}
	if !strings.EqualFold(ids[CoupleDungeonID], "dungeon/china/chn_wedding_couple.dgn") {
		return Dungeon{}, fmt.Errorf("unexpected couple dungeon index %q", ids[CoupleDungeonID])
	}
	maps, e := ordinaryIndexedPaths(a, "list/map.lst")
	if e != nil {
		return Dungeon{}, e
	}
	if !strings.EqualFold(maps[CoupleMapID], coupleMapPath) {
		return Dungeon{}, fmt.Errorf("unexpected couple map index %q", maps[CoupleMapID])
	}
	d, e := ReadScript(a, ids[CoupleDungeonID])
	if e != nil {
		return Dungeon{}, e
	}
	m, e := ReadScript(a, coupleMapPath)
	if e != nil {
		if d.SHA256 != coupleDungeonSHA && d.SHA256 != coupleDungeonCacheSHA {
			return Dungeon{}, fmt.Errorf("supplemental couple map requires matching source dungeon")
		}
		m, e = exactNativeSupplement567(a, coupleMapPath)
		if e != nil {
			return Dungeon{}, e
		}
	}
	return projectCoupleDungeon(d, m)
}
func projectCoupleDungeon(d, m Script) (Dungeon, error) {
	var out Dungeon
	// Compare the original five-byte native cells, not only JSON metadata.
	var raw []byte
	for _, t := range m.Cells {
		raw = append(raw, t.Type)
		raw = binary.LittleEndian.AppendUint32(raw, uint32(t.Value))
	}
	hash := sha256.Sum256(raw)
	if d.SHA256 != coupleDungeonSHA && d.SHA256 != coupleDungeonCacheSHA || m.SHA256 != coupleMapSHA || hex.EncodeToString(hash[:]) != coupleMapSHA || !strings.EqualFold(m.Path, coupleMapPath) {
		return out, fmt.Errorf("couple source checksum mismatch")
	}
	for t, v := range map[string][]int32{"[required item]": {10002609, 3, 1}, "[minimum required level]": {30}, "[basis level]": {50}, "[size]": {1, 1}, "[start map]": {0, 0}, "[boss map]": {0, 0}, "[limit party count]": {2}, "[prohibit practice]": {1}, "[designate dungeon difficulty]": {2}} {
		if !roadInts(section(d.Cells, t), v...) {
			return out, fmt.Errorf("couple rule mismatch %s", t)
		}
	}
	typ := section(d.Cells, "[dungeon type]")
	grid := section(d.Cells, "[greed]")
	if len(typ) != 1 || typ[0].Text != "wedding couple" || len(grid) != 1 || grid[0].Text != "BB" || !hasSection(d.Cells, "[no fatigue]") || !hasSection(d.Cells, "[disable exp]") || !hasSection(d.Cells, "[disable clear reward]") || !roadInts(section(m.Cells, "[dungeon]"), 3541) {
		return out, fmt.Errorf("couple maze mismatch")
	}
	if len(firstNonEmptySection(d.Cells, "[map specification]")) != 0 {
		return out, fmt.Errorf("unexpected explicit map row")
	}
	// Original one-cell BB maze omits a map specification. Legacy R175
	// resolves the unique indexed native wedding map (25294) for this case.
	monsters, e := projectMonsters(m, 50)
	if e != nil {
		return out, e
	}
	if len(monsters) != 3 || monsters[0].Template != 64760 || monsters[1].Template != 64761 || monsters[2].Template != 64762 || monsters[2].Rank != 3 {
		return out, fmt.Errorf("unexpected couple actors")
	}
	return Dungeon{ID: 3541, ClearMap: 25294, Difficulty: 2, MinimumLevel: 30, Source: d, NoFatigue: true, NoExperience: true, ExcludeGoldDrop: true, Basis: 50, Rooms: []Room{{ID: 25294, Source: m, Monsters: monsters}}}, nil
}
