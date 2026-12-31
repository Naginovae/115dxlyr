package catalog

import (
	"fmt"
	"math"
	"slices"

	"dnflocal/internal/pvf"
)

// DungeonEntryCost describes one required [cost]. Items lists the allowed
// items in source order, including Item (the default) exactly once. The
// replacement list contains plain IDs, so each item supplies one unit.
type DungeonEntryCost struct {
	Item, Count uint32
	Items       []uint32
	Discounts   map[string]uint32 `json:",omitempty"`
	// Holding one of these passes waives this cost. The pass is retained,
	// and the dungeon's fatigue requirement still applies.
	RetainedPasses []uint32 `json:",omitempty"`
}

type orderEntryTables struct {
	materials       map[uint32][]uint32
	fame            [][]pvf.Token
	endkeeperPasses []uint32
}

func readOrderEntryTables(a *pvf.Archive, hasEndkeeper bool) (orderEntryTables, error) {
	stones, err := a.Tokens("etc/detectionstone.etc")
	if err != nil {
		return orderEntryTables{}, err
	}
	materials, err := orderTransMaterials(stones)
	if err != nil {
		return orderEntryTables{}, fmt.Errorf("etc/detectionstone.etc: %w", err)
	}
	antiEvil, err := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if err != nil {
		return orderEntryTables{}, err
	}
	groups, err := textBlocks(antiEvil, "specific info")
	if err != nil {
		return orderEntryTables{}, fmt.Errorf("etc/dungeonetc/antievilinfo.etc: %w", err)
	}
	tables := orderEntryTables{materials: materials, fame: groups}
	if !hasEndkeeper {
		return tables, nil
	}
	passes, err := a.Tokens("etc/freepassitem.etc")
	if err != nil {
		return orderEntryTables{}, err
	}
	tables.endkeeperPasses, err = endkeeperRetainedPasses(passes)
	if err != nil {
		return orderEntryTables{}, fmt.Errorf("etc/freepassitem.etc: %w", err)
	}
	return tables, nil
}

func endkeeperRetainedPasses(cells []pvf.Token) ([]uint32, error) {
	rows, err := textSingleBlock(cells, "endkeeper of order inf freepass item")
	if err != nil {
		return nil, err
	}
	if len(rows)%3 != 0 {
		return nil, fmt.Errorf("incomplete endkeeper pass row")
	}
	var ids []uint32
	for i := 0; i < len(rows); i += 3 {
		id, count, consume := rows[i], rows[i+1], rows[i+2]
		if id.Type != 0 || id.Value <= 0 || count.Type != 0 || count.Value != 1 ||
			consume.Type != 0 || consume.Value != 0 {
			return nil, fmt.Errorf("invalid retained endkeeper pass at row %d", i/3)
		}
		if !slices.Contains(ids, uint32(id.Value)) {
			ids = append(ids, uint32(id.Value))
		}
	}
	return ids, nil
}

func orderTransMaterials(cells []pvf.Token) (map[uint32][]uint32, error) {
	// The file also contains booster and shop lists with different rules.
	raw, err := textSingleBlock(cells, "trans material list")
	if err != nil {
		return nil, err
	}
	blocks := ordinaryBlocks(raw)
	out := make(map[uint32][]uint32)
	for len(blocks) > 0 {
		if len(blocks) < 3 || blocks[0].Tag != "[default index]" || blocks[1].Tag != "[list]" ||
			blocks[2].Tag != "[/list]" || len(blocks[0].Values) != 1 {
			return nil, fmt.Errorf("invalid trans material row")
		}
		key := blocks[0].Values[0]
		if key.Type != 0 || key.Value <= 0 || out[uint32(key.Value)] != nil {
			return nil, fmt.Errorf("invalid or duplicate trans material index %d", key.Value)
		}
		item := uint32(key.Value)
		var ids []uint32
		for _, t := range blocks[1].Values {
			if t.Type != 0 || t.Value <= 0 {
				return nil, fmt.Errorf("invalid replacement for item %d", item)
			}
			if !slices.Contains(ids, uint32(t.Value)) {
				ids = append(ids, uint32(t.Value))
			}
		}
		if !slices.Contains(ids, item) {
			ids = append(ids, item)
		}
		out[item] = ids
		blocks = blocks[3:]
	}
	return out, nil
}

func (t orderEntryTables) costs(cells []pvf.Token) ([]DungeonEntryCost, error) {
	required, err := textSingleBlock(cells, "required item with trans")
	if err != nil {
		return nil, err
	}
	rows, err := textBlocks(required, "cost")
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("missing or invalid entry costs")
	}
	var costs []DungeonEntryCost
	seen := make(map[uint32]bool)
	covered := 0
	for _, row := range rows {
		covered += len(row) + 2 // [cost] ... [/cost]
		pair := section(row, "[default]")
		if len(pair) != 2 || row[0].Text != "[default]" || pair[0].Type != 0 || pair[0].Value <= 0 || pair[1].Type != 0 || pair[1].Value <= 0 {
			return nil, fmt.Errorf("invalid default material or count")
		}
		cost := DungeonEntryCost{Item: uint32(pair[0].Value), Count: uint32(pair[1].Value)}
		cost.Items = t.materials[cost.Item]
		if len(cost.Items) == 0 {
			return nil, fmt.Errorf("missing trans material list for item %d", cost.Item)
		}
		for _, id := range cost.Items {
			if seen[id] {
				return nil, fmt.Errorf("overlapping entry costs for item %d", id)
			}
			seen[id] = true
		}
		// Additional rules could change the quantity owed. Only accept the
		// optional named discount block after the default item and count.
		if tail := row[3:]; len(tail) > 0 {
			discount, err := textSingleBlock(tail, "discount")
			if err != nil || len(discount)+2 != len(tail) || len(discount)%2 != 0 {
				return nil, fmt.Errorf("invalid entry discount for item %d", cost.Item)
			}
			cost.Discounts = make(map[string]uint32)
			for i := 0; i < len(discount); i += 2 {
				label, value := discount[i], discount[i+1]
				if label.Type != 6 || label.Text == "" || value.Type != 0 || value.Value <= 0 ||
					uint32(value.Value) > cost.Count || cost.Discounts[label.Text] != 0 {
					return nil, fmt.Errorf("invalid %q discount for item %d", label.Text, cost.Item)
				}
				cost.Discounts[label.Text] = uint32(value.Value)
			}
		}
		costs = append(costs, cost)
	}
	if covered != len(required) {
		return nil, fmt.Errorf("unsupported entry material rule")
	}
	return costs, nil
}

// These single-room dungeons have the same fame gate on every difficulty.
// A different threshold would need a difficulty-aware check at selection.
func (t orderEntryTables) minimumFame(id uint32) (uint32, error) {
	var fame uint32
	for _, group := range t.fame {
		index, _, ok := ordinarySingleInt(group, "[dungeon index]")
		if !ok || index != int64(id) {
			continue
		}
		values, err := textSingleBlock(group, "difficult")
		if err != nil || len(values) == 0 || len(values)%2 != 0 || fame != 0 {
			return 0, fmt.Errorf("invalid or duplicate fame definition")
		}
		for i := 0; i < len(values); i += 2 {
			level, value := values[i], values[i+1]
			if level.Type != 6 || value.Type != 0 || value.Value <= 0 ||
				(fame != 0 && fame != uint32(value.Value)) {
				return 0, fmt.Errorf("unsupported fame gate at difficulty %q", level.Text)
			}
			fame = uint32(value.Value)
		}
	}
	if fame == 0 {
		return 0, fmt.Errorf("missing dungeon fame gate")
	}
	return fame, nil
}

func (t orderEntryTables) apply(mazes []orderMaze) error {
	if len(mazes) == 0 {
		return fmt.Errorf("no mazes")
	}
	d := mazes[0].dungeon
	cells := d.Source.Cells
	minimum, _, valid := ordinarySingleInt(cells, "[minimum enter fatigue]")
	if !valid || minimum < 1 || minimum > math.MaxUint16 {
		return fmt.Errorf("invalid minimum fatigue")
	}
	free, _, valid := ordinarySingleInt(cells, "[free entry clear count]")
	if !valid || free < 0 {
		return fmt.Errorf("invalid free entry clear count")
	}
	if !hasSection(cells, "[early process entry cost]") || !hasSection(cells, "[enter limit anti evil]") {
		return fmt.Errorf("unsupported entry rules")
	}
	fame, err := t.minimumFame(d.ID)
	if err != nil {
		return err
	}
	costs, err := t.costs(cells)
	if err != nil {
		return err
	}
	if d.ID == endkeeperDungeonID {
		if len(costs) != 1 {
			return fmt.Errorf("ambiguous endkeeper pass coverage")
		}
		costs[0].RetainedPasses = t.endkeeperPasses
	}
	for i := range mazes {
		m := &mazes[i].dungeon
		m.EntryCosts = costs
		m.MinimumFame = fame
		m.MinimumFatigue = uint16(minimum)
		m.FreeEntryClearCount = uint32(free)
	}
	return nil
}
