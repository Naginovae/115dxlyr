package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

// SeasonItems567 reads just the materialized scripts in this version-specific
// cache. The full indices are references, never a replacement for the old
// archive. Missing equipment must match the old source by both ID and path.
func (t *UpgradeTicketCatalog) SeasonItems567(a *pvf.Archive) (map[uint32]Item, map[uint32]bool, []uint32, error) {
	if t == nil || t.archive == nil {
		return nil, nil, nil, fmt.Errorf("season shop requires item archive")
	}
	items := map[uint32]Item{}
	avatar := map[uint32]bool{}
	var timed []uint32
	for _, index := range []string{"list/stackable.lst", "list/equipment.lst"} {
		stack := index == "list/stackable.lst"
		cells, err := a.Tokens(index)
		if err != nil {
			return nil, nil, nil, err
		}
		files, err := IndexedPaths(cells)
		if err != nil {
			return nil, nil, nil, err
		}
		for id, name := range files {
			path := strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
			_, included := a.FindFile(path)
			if !stack && (strings.Contains(path, "/avatar/") || strings.Contains(path, "/at_avatar/")) {
				base := strings.ReplaceAll(t.equipmentPaths[id], "\\", "/")
				if included || strings.EqualFold(base, path) {
					avatar[id] = true
				}
			}
			if !included {
				continue
			}
			script, err := ReadScript(a, path)
			if err != nil {
				return nil, nil, nil, err
			}
			if len(SectionTokens(script, "[expiration date]")) > 0 {
				timed = append(timed, id)
			}
			script.Cells = pvf.PermanentItemTokens(script.Cells)
			var item Item
			if stack {
				item, err = ProjectBoxItem(id, script, true)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("season item %d: %w", id, err)
				}
			} else {
				kind := SectionTokens(script, "[equipment type]")
				if !avatar[id] || len(kind) == 0 || !strings.Contains(kind[0].Text, "avatar") {
					return nil, nil, nil, fmt.Errorf("invalid season avatar %d", id)
				}
				item = Item{ID: id, Kind: kind[0].Text, Source: script}
			}
			items[id] = item
		}
	}
	return items, avatar, timed, nil
}

// RegisterSeason567 is called at startup only, after validating all grants.
// Cache lookup must use the supplemental script even after that DB closes.
func (t *UpgradeTicketCatalog) RegisterSeason567(g *Gameplay, items map[uint32]Item, timed []uint32) {
	if g.Items == nil {
		g.Items = map[uint32]Item{}
	}
	if t.stackCache == nil {
		t.stackCache = map[uint32]Script{}
	}
	if t.equipCache == nil {
		t.equipCache = map[uint32]Script{}
	}
	for id, item := range items {
		if item.Stackable {
			t.stackablePaths[id] = item.Source.Path
			t.stackCache[id] = item.Source
		} else {
			t.equipmentPaths[id] = item.Source.Path
			t.equipCache[id] = item.Source
		}
		g.Items[id] = item
	}
	g.TimedItems = append(g.TimedItems, timed...)
}
