package catalog

import (
	"fmt"
)

const (
	RoadSearchEvent  = 801
	roadSearchScript = roadTownRoot + "_search/specevent.evt"
	roadSearchBook   = 490044368
	roadSearchTicket = 490044369
)

// 56.5 changed event index 801 from attendance to Primeval Road.
// Verify both the path and all the mission definitions before enabling it.
type RoadSearch struct {
	Missions [10]RoadSearchMission
}

type RoadSearchMission struct {
	Kind        string
	Target      uint32
	Daily       bool
	Goal, Limit int
	Item, Count uint32
}

func (l *PrimevalRoadLoot) importRoadSearch(idx *raidRewardIndex) (*RoadSearch, error) {
	scripts, err := roadScripts(idx.archive, "event", map[uint32]string{RoadSearchEvent: roadSearchScript})
	if err != nil {
		return nil, err
	}
	ts := scripts[RoadSearchEvent].Cells
	rows, err := textBlocks(ts, "mission")
	if err != nil || len(rows) != 10 || !hasSection(ts, "[use integrated db]") || !roadInts(section(ts, "[level limit]"), 1) {
		return nil, fmt.Errorf("invalid primeval road search script")
	}
	const clear = "dungeon_clear_by_index"
	r := &RoadSearch{Missions: [10]RoadSearchMission{
		{"connect", 0, true, 1, 1, 490044321, 5},
		{clear, PrimevalRoadDungeonID, true, 5, 1, 490044370, 50},
		{"kill_monster", 407005643, false, 2, 18, 490044370, 25},
		{"kill_monster", 407005644, false, 2, 18, 490044370, 25},
		{"acquire_primeval_item", 0, false, 3, 18, 490044370, 50},
		{clear, PrimevalRoadDungeonID, false, 150, 1, roadSearchBook, 2},
		{clear, PrimevalRoadDungeonID, false, 300, 1, roadSearchTicket, 1},
		{clear, PrimevalRoadDungeonID, false, 450, 1, roadSearchTicket, 1},
		{clear, PrimevalRoadDungeonID, false, 600, 1, roadSearchTicket, 1},
		{clear, PrimevalRoadDungeonID, true, 20000, 1, 0, 0},
	}}
	for i, row := range rows {
		m := r.Missions[i]
		kind, reset := section(row, "[mission type]"), section(row, "[reset type]")
		params := []int32{0}
		if m.Target != 0 {
			params = []int32{1, int32(m.Target)}
		}
		period, repeat := "accumulate", int32(0)
		if m.Daily {
			period = "daily"
		}
		if m.Limit > 1 {
			repeat = int32(m.Limit)
		}
		if !roadInts(section(row, "[index]"), int32(i)) || len(kind) != 1 || kind[0].Text != m.Kind ||
			!roadInts(section(row, "[params]"), params...) || len(reset) != 1 || reset[0].Text != period ||
			!roadInts(section(row, "[mission count]"), int32(m.Goal)) || !roadInts(section(row, "[repeat count]"), repeat) ||
			i < 2 && !roadInts(section(row, "[daily count limit]"), int32(m.Goal)) {
			return nil, fmt.Errorf("unexpected primeval road search mission %d", i)
		}
		items := section(row, "[reward item]")
		if m.Item == 0 {
			if len(items) > 0 {
				return nil, fmt.Errorf("unexpected road search counter reward")
			}
			continue
		}
		if !roadInts(items, 1, int32(m.Item), int32(m.Count)) {
			return nil, fmt.Errorf("unexpected primeval road search reward %d", i)
		}
		if err := l.importItem(idx, m.Item, true); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// A matching ground drop must be both from the road and actual grade 8.
// A mailbox from a different dungeon holding the same template does not count.
func (l *PrimevalRoadLoot) SearchEquipment(id uint32) bool {
	item, ok := l.Items[id]
	return ok && !item.Stackable && roadInts(section(item.Source.Cells, "[rarity]"), 8)
}

// BindRoadSearchUpgrades runs before the event archive is closed. The base
// table predates the two template IDs, so retain the new decoded scripts in
// the existing caches and reuse the standard C80 / C205 eligibility rules.
func BindRoadSearchUpgrades(road *PrimevalRoad, amp *Amplification, tickets *UpgradeTicketCatalog) error {
	if road == nil || road.Loot == nil || road.Loot.Search == nil || amp == nil || tickets == nil {
		return fmt.Errorf("missing primeval road search or upgrade rules")
	}
	book := road.Loot.Items[roadSearchBook].Source
	ticket := road.Loot.Items[roadSearchTicket].Source
	rule, err := tickets.ParseFixedRule(ticket)
	if err != nil || rule.Mode != UpgradeModeAmplify || rule.Level != 10 || rule.Percent != 100 {
		return fmt.Errorf("invalid road search amplification ticket")
	}
	// 490042605 is the previous edition of this exact +7 book.
	base, ok := amp.Books[490042605]
	old, err := amp.BookScript(490042605)
	if !ok || err != nil || base.Kind != AmplifyKindRandom || base.Count != 1 || base.Option != "[all]" ||
		!roadInts(section(book.Cells, "[amplification random value]"), 7, 100) {
		return fmt.Errorf("missing compatible road search book")
	}
	for _, tag := range []string{"[amplification random value]", "[action usable place]", "[stackable type]", "[usable job]", "[minimum level]"} {
		x, y := section(old.Cells, tag), section(book.Cells, tag)
		if len(x) == 0 || len(x) != len(y) {
			return fmt.Errorf("missing road search book rule %s", tag)
		}
		for i, c := range x {
			if c.Type != y[i].Type || c.Text != y[i].Text || c.Type == 0 && c.Value != y[i].Value {
				return fmt.Errorf("mismatched road search book rule %s", tag)
			}
		}
	}
	base.Item = roadSearchBook
	amp.Books[roadSearchBook] = base
	amp.StackablePaths[roadSearchBook], amp.bookCache[roadSearchBook] = book.Path, book
	for _, id := range []uint32{roadSearchBook, roadSearchTicket, 490044321, 490044370} {
		s := road.Loot.Items[id].Source
		tickets.stackablePaths[id], tickets.stackCache[id] = s.Path, s
	}
	return nil
}
