package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

// Verify every source-authored dungeon and every map referenced by its authored
// mazes. This is not a 567 battle-wire proof; unsupported scripted objectives
// still require their native handlers before an entry can be enabled.
func ValidateParadoxBattleSources567(a *pvf.Archive, r ParadoxBattleCatalog567, lookup func(uint32) (Item, bool)) (int, int, error) {
	if a == nil || a.Snapshot().Checksum != ParadoxSource567 || lookup == nil {
		return 0, 0, fmt.Errorf("wrong paradox source")
	}
	idx, e := loadRaidStartIndex(a)
	if e != nil {
		return 0, 0, e
	}
	dungeons := map[uint32]bool{}
	items := map[uint32]bool{}
	for _, p := range r.Prizes() {
		if p.Item != 0 && !items[p.Item] {
			d, ok := lookup(p.Item)
			if !ok || d.ID != p.Item || !d.Stackable || p.Quantity > EffectiveStackLimit(d.StackLimit) {
				return 0, 0, fmt.Errorf("paradox prize %d unavailable", p.Item)
			}
			items[p.Item] = true
		}
		if dungeons[p.Dungeon] {
			continue
		}
		path := idx.dungeons[p.Dungeon]
		if !strings.Contains(strings.ReplaceAll(strings.ToLower(path), "\\", "/"), "labyrinthofparadox/") {
			return 0, 0, fmt.Errorf("paradox dungeon %d wrong source", p.Dungeon)
		}
		s, e := ResolveScript(a, path)
		if e != nil {
			return 0, 0, e
		}
		ty := section(s.Cells, "[dungeon type]")
		lv, _, ok := ordinarySingleInt(s.Cells, "[minimum required level]")
		if len(ty) != 1 || ty[0].Text != "labyrinth of paradox" || !ok || lv != 115 || !hasSection(s.Cells, "[no fatigue]") {
			return 0, 0, fmt.Errorf("paradox dungeon %d invalid admission", p.Dungeon)
		}
		groups := sectionCellGroups(s.Cells, "[map specification]")
		if len(groups) == 0 {
			return 0, 0, fmt.Errorf("no paradox maps")
		}
		for _, group := range groups {
			count := 0
			for i := 0; i < len(group); {
				ty := group[i].Text
				if ty != "map" && ty != "boss" && ty != "layered" || i+3 >= len(group) || group[i+1].Type != 0 || group[i+2].Type != 0 {
					return 0, 0, fmt.Errorf("unknown map row %d %s", p.Dungeon, ty)
				}
				j := i + 3
				for j < len(group) && group[j].Type == 0 {
					id := uint32(group[j].Value)
					if idx.maps[id] == "" {
						return 0, 0, fmt.Errorf("paradox map %d absent", id)
					}
					if _, e = ResolveScript(a, idx.maps[id]); e != nil {
						return 0, 0, e
					}
					j++
					count++
					if ty != "layered" {
						break
					}
				}
				if j == i+3 {
					return 0, 0, fmt.Errorf("empty map row")
				}
				i = j
			}
			if count == 0 {
				return 0, 0, fmt.Errorf("empty paradox maze")
			}
		}
		dungeons[p.Dungeon] = true
	}
	return len(dungeons), len(items), nil
}
