package catalog

import (
	"fmt"
	"maps"
	"slices"

	"dnflocal/internal/pvf"
)

// ApplyOrderTickets567 changes only the accepted materials for this profile.
// The shared entry planner already combines partial stacks in source order,
// checks retained passes first and charges fatigue and materials atomically.
func ApplyOrderTickets567(order *Dungeons, events *pvf.Archive) error {
	if order == nil || !order.Source.PermanentItems || !events.PermanentItems() {
		return fmt.Errorf("missing permanent 56.7 order dungeon sources")
	}
	stones, err := events.Tokens("etc/detectionstone.etc")
	if err != nil {
		return err
	}
	materials, err := orderTransMaterials(stones)
	if err != nil {
		return fmt.Errorf("56.7 detectionstone: %w", err)
	}
	// Both event items must precede the normal material. The in-game notice
	// uses the default (last) item for any remaining shortage.
	for _, pair := range [][2]uint32{{10362429, 490044503}, {10419203, 490044730}} {
		group := materials[pair[0]]
		if !slices.Contains(group, pair[1]) || group[len(group)-1] != pair[0] {
			return fmt.Errorf("missing 56.7 event alternative %d for %d", pair[1], pair[0])
		}
		script, err := events.Tokens(fmt.Sprintf("stackable/490044001/chn_%d.stk", pair[1]))
		if err != nil {
			return err
		}
		kind := section(script, "[stackable type]")
		if len(kind) != 2 || kind[0].Type != 6 || kind[0].Text != "[material]" || kind[1].Type != 0 || kind[1].Value != 0 {
			return fmt.Errorf("invalid event material %d", pair[1])
		}
	}
	tables := orderEntryTables{materials: materials}
	// Maze variants share entry slices. Copy before updating and publish only
	// after all three dungeon definitions have passed the cross-version checks.
	next := slices.Clone(order.Dungeons)
	for i := range next {
		d := &next[i]
		if d.QuestID != 0 || d.ID != endkeeperDungeonID && d.ID != 100005067 && d.ID != 100005068 {
			continue
		}
		cells, err := events.Tokens(d.Source.Path)
		if err != nil {
			return err
		}
		fatigue, _, valid := ordinarySingleInt(cells, "[use fatigue only start dungeon]")
		minFatigue, _, minValid := ordinarySingleInt(cells, "[minimum enter fatigue]")
		free, _, freeValid := ordinarySingleInt(cells, "[free entry clear count]")
		if !valid || fatigue != int64(d.EntryFatigue) || !minValid || minFatigue != int64(d.MinimumFatigue) ||
			!freeValid || free != int64(d.FreeEntryClearCount) || !hasSection(cells, "[early process entry cost]") {
			return fmt.Errorf("56.7 dungeon %d has different entry rules", d.ID)
		}
		costs, err := tables.costs(cells)
		if err != nil {
			return fmt.Errorf("56.7 dungeon %d: %w", d.ID, err)
		}
		if len(costs) != len(d.EntryCosts) {
			return fmt.Errorf("56.7 dungeon %d cost group count changed", d.ID)
		}
		d.EntryCosts = slices.Clone(d.EntryCosts)
		for j, cost := range costs {
			prev := &d.EntryCosts[j]
			if cost.Item != prev.Item || cost.Count != prev.Count || !maps.Equal(cost.Discounts, prev.Discounts) {
				return fmt.Errorf("56.7 dungeon %d cost %d changed", d.ID, j)
			}
			prev.Items = cost.Items
		}
	}
	order.Dungeons = next
	return nil
}
