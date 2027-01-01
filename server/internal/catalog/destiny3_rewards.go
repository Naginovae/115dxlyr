package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// Only Phases is a grant table. DUD3_Reward_UI_08 limits each phase to
// once per day. Payment and the day boundary belong to the save transaction.
type Destiny3Rewards struct {
	Phases     [5]RaidReward
	NodePoints [5][8]uint32 // zero-based phase, script node type 1..7
	MaxAngel   uint32
	Blessing   [8]Destiny3Blessing // script indices 0..7, profile IDs 1..8
	Bonus      RaidReward          // the event names the item but gives no trigger
	Currency   Item                // NPC exchange material, not the in-run shop points
	Relics     map[uint32]uint32   // event inventory item -> in-run equipment
	Items      map[uint32]Item
	shopPoints map[uint32]uint32
}

type Destiny3Blessing struct {
	MaxRank                 uint32
	Cost                    uint32
	Name                    string
	Effect                  int32 // raw value in the source blessing table
	Mode                    int32 // raw source flag; interpretation belongs to the specific effect
	Title, Explain, Tooltip string
}

// ShopPoints returns the base in-run shop balance increment, not gold or a
// stackable. The caller must first validate this kill against the active wave.
func (r *Destiny3Rewards) ShopPoints(monster uint32) (uint32, bool) {
	if r == nil {
		return 0, false
	}
	v, ok := r.shopPoints[monster]
	return v, ok
}

// ImportDestiny3Rewards uses the two event scripts in the 2026 directory.
// The second script retains a legacy seven-sins prize. It is not one of
// the five clear rewards and must not activate the 2021 payout path.
func ImportDestiny3Rewards(a *pvf.Archive) (*Destiny3Rewards, error) {
	if a == nil {
		return nil, fmt.Errorf("missing destiny III reward archive")
	}
	main, err := a.Tokens(destiny3TownRoot + "/decisionsuntodestiny.evt")
	if err != nil {
		return nil, err
	}
	rules, err := a.Tokens(destiny3TownRoot + "/decisionsuntodestiny2.evt")
	if err != nil {
		return nil, err
	}
	r := &Destiny3Rewards{Items: make(map[uint32]Item), Relics: make(map[uint32]uint32)}
	if err := r.readNodePoints(rules); err != nil {
		return nil, err
	}
	if err := r.readBlessings(main); err != nil {
		return nil, err
	}
	spawn, err := a.Tokens(destiny3TownRoot + "/etc/decisionsuntodestinyspawnsystem.etc")
	if err != nil {
		return nil, err
	}
	if err := r.readShopPoints(spawn); err != nil {
		return nil, err
	}
	index, err := ordinaryIndexedPaths(a, "list/stackable.lst")
	if err != nil {
		return nil, err
	}
	load := func(id uint32, kind string) (Item, error) {
		if index[id] == "" {
			return Item{}, fmt.Errorf("missing destiny III item %d in stackable index", id)
		}
		s, err := ResolveScript(a, index[id])
		if err != nil {
			return Item{}, err
		}
		item, reason := parseGroundStackable(id, s)
		attach := section(s.Cells, "[attach type]")
		if reason != "" || item.Kind != kind || len(attach) != 1 || attach[0].Text != "[account]" {
			return Item{}, fmt.Errorf("invalid destiny III item %d, type %q: %s", id, item.Kind, reason)
		}
		r.Items[id] = item
		return item, nil
	}
	if err := r.readPayouts(main, load); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Destiny3Rewards) readBlessings(rules []pvf.Token) error {
	rows, err := textSingleBlock(rules, "archangels blessing")
	// name, index, three localized strings, max rank, cost, effect, percent.
	if err != nil || len(rows) != 9*len(r.Blessing) {
		return fmt.Errorf("invalid destiny III blessing table")
	}
	var result [8]Destiny3Blessing
	names := map[string]bool{}
	for off := 0; off < len(rows); off += 9 {
		name, id, rank, cost, effect, mode := rows[off], rows[off+1], rows[off+5], rows[off+6], rows[off+7], rows[off+8]
		if name.Type != 6 || name.Text == "" || names[name.Text] || id.Type != 0 || id.Value < 0 || int(id.Value) >= len(result) || result[id.Value].Cost != 0 ||
			rows[off+2].Type != 8 || rows[off+3].Type != 8 || rows[off+4].Type != 8 ||
			rank.Type != 0 || rank.Value < 1 || rank.Value > 255 || cost.Type != 0 || cost.Value < 1 || uint32(cost.Value) > r.MaxAngel ||
			effect.Type != 0 || effect.Value <= 0 || mode.Type != 0 || mode.Value < 0 || mode.Value > 1 {
			return fmt.Errorf("invalid destiny III blessing row %d", off/9)
		}
		names[name.Text] = true
		result[id.Value] = Destiny3Blessing{MaxRank: uint32(rank.Value), Cost: uint32(cost.Value), Name: name.Text, Effect: effect.Value, Mode: mode.Value,
			Title: rows[off+2].Reference, Explain: rows[off+3].Reference, Tooltip: rows[off+4].Reference}
	}
	r.Blessing = result
	return nil
}

func (r *Destiny3Rewards) readShopPoints(spawn []pvf.Token) error {
	shop, err := textSingleBlock(spawn, "monster shop point")
	if err != nil || !roadInts(sectionCells(shop, "[default]"), 2) {
		return fmt.Errorf("invalid destiny III shop point default")
	}
	def := uint32(section(shop, "[default]")[0].Value)
	// Apply the default only to known spawns, never to arbitrary client IDs
	// or the two placeholder actors in the starting room.
	points := make(map[uint32]uint32)
	for _, row := range sectionCellGroups(spawn, "[monster]") {
		if len(row) != 3 || row[0].Type != 0 || row[0].Value <= 0 {
			return fmt.Errorf("invalid destiny III wave monster")
		}
		points[uint32(row[0].Value)] = def
	}
	chest := sectionCells(spawn, "[gold chest replace]")
	if !roadInts(chest, 5, 407003954, 50) {
		return fmt.Errorf("invalid destiny III chest replacement")
	}
	points[uint32(chest[1].Value)] = def
	info, err := textSingleBlock(shop, "info")
	if err != nil || len(info) != 45*2 {
		return fmt.Errorf("incomplete destiny III monster shop values")
	}
	seen := make(map[uint32]bool)
	for i := 0; i < len(info); i += 2 {
		value, id := info[i], uint32(info[i+1].Value)
		if value.Type != 0 || value.Value <= 0 || info[i+1].Type != 0 || points[id] == 0 || seen[id] {
			return fmt.Errorf("invalid destiny III monster shop point for %d", id)
		}
		seen[id] = true
		points[id] = uint32(value.Value)
	}
	excluded, err := textSingleBlock(spawn, "count exception monster list")
	if err != nil {
		return err
	}
	for _, v := range excluded {
		delete(points, uint32(v.Value))
	}
	r.shopPoints = points
	return nil
}

func (r *Destiny3Rewards) readPayouts(main []pvf.Token, load func(uint32, string) (Item, error)) error {
	dungeon, err := textSingleBlock(main, "dungeon index")
	if err != nil || !roadInts(dungeon, Destiny3DungeonID) {
		return fmt.Errorf("wrong dungeon for destiny III rewards")
	}
	clear, err := textSingleBlock(main, "dungeon clear reward")
	if err != nil || len(clear) != len(r.Phases)*3 {
		return fmt.Errorf("invalid destiny III reward phases")
	}
	potion, err := load(490043860, "[waste]")
	if err != nil {
		return err
	}
	for i := range r.Phases {
		row := clear[i*3 : i*3+3]
		if row[0].Type != 3 || row[0].Text != "[reward phase info]" || !roadInts(row[1:], int32(potion.ID), 2) {
			return fmt.Errorf("unexpected destiny III phase %d reward", i+1)
		}
		r.Phases[i] = RaidReward{Item: potion.ID, Count: uint32(row[2].Value), Stackable: true, Kind: potion.Kind, StackLimit: potion.StackLimit}
	}
	bonus := sectionCells(main, "[bonus item]")
	if !roadInts(bonus, 490043863, 1) {
		return fmt.Errorf("invalid destiny III bonus item")
	}
	box, err := load(uint32(bonus[0].Value), "[upgradable legacy]")
	if err != nil {
		return err
	}
	r.Bonus = RaidReward{Item: box.ID, Count: uint32(bonus[1].Value), Stackable: true, Kind: box.Kind, StackLimit: box.StackLimit}

	// [need material] describes a shop cost, never a currency drop.
	cost := section(potion.Source.Cells, "[need material]")
	if !roadInts(cost, 490043849, 10) {
		return fmt.Errorf("unexpected destiny III shop material")
	}
	r.Currency, err = load(uint32(cost[0].Value), "[material]")
	if err != nil {
		return err
	}
	if !roadInts(section(r.Currency.Source.Cells, "[stack in account inventory]"), 1) {
		return fmt.Errorf("invalid destiny III shop currency inventory")
	}

	pairs, err := textSingleBlock(main, "equip index info")
	if err != nil || len(pairs) != 24*2 {
		return fmt.Errorf("invalid destiny III relic table")
	}
	for i := 0; i < len(pairs); i += 2 {
		id, equip := uint32(pairs[i].Value), uint32(pairs[i+1].Value)
		if pairs[i].Type != 0 || pairs[i+1].Type != 0 || id < 490042923 || id > 490042946 ||
			r.Relics[id] != 0 || equip != 400311069+(id-490042923) {
			return fmt.Errorf("invalid destiny III relic %d -> %d", id, equip)
		}
		item, err := load(id, "[material]")
		if err != nil {
			return err
		}
		if !roadInts(section(item.Source.Cells, "[stack in account decisions unto destiny inventory]"), 1) {
			return fmt.Errorf("destiny III relic %d missing event inventory flag", id)
		}
		r.Relics[id] = equip
	}
	return nil
}

func (r *Destiny3Rewards) readNodePoints(rules []pvf.Token) error {
	cap := sectionCells(rules, "[max archangel point]")
	if !roadInts(cap, 50000) {
		return fmt.Errorf("invalid destiny III blessing limit")
	}
	r.MaxAngel = uint32(cap[0].Value)
	rows, err := textSingleBlock(rules, "archangel point per node info")
	if err != nil || len(rows) != 7*6 {
		return fmt.Errorf("invalid destiny III node score table")
	}
	var seen [8]bool
	for i := 0; i < len(rows); i += 6 {
		node := rows[i].Value
		if rows[i].Type != 0 || node < 1 || node > 7 || seen[node] {
			return fmt.Errorf("invalid destiny III score node %d", node)
		}
		seen[node] = true
		for phase := range r.NodePoints {
			n := rows[i+1+phase]
			if n.Type != 0 || n.Value < 0 || uint32(n.Value) > r.MaxAngel {
				return fmt.Errorf("invalid destiny III score at phase %d node %d", phase+1, node)
			}
			r.NodePoints[phase][node] = uint32(n.Value)
		}
	}
	return nil
}
