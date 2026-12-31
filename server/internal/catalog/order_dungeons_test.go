package catalog

import (
	"maps"
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestOrderMazeVariants(t *testing.T) {
	maze := func(rate, room, boss int32) []pvf.Token {
		return []pvf.Token{
			tag("[maze info]"), tag("[size]"), num(1), num(1), tag("[maze chance rate]"), num(rate),
			tag("[map specification]"), str("boss"), num(0), num(0), num(room), tag("[/map specification]"),
			tag("[start map]"), num(0), num(0), tag("[boss map]"), num(0), num(0),
			tag("[clear condition]"), tag("[hunt boss]"), num(boss), num(1), tag("[/clear condition]"),
		}
	}
	source := func(second []pvf.Token) Script {
		return Script{Cells: slices.Concat(
			[]pvf.Token{tag("[minimum required level]"), num(115), tag("[basis level]"), num(145)},
			maze(999_000, 11, 21), second,
			[]pvf.Token{tag("[use fatigue only start dungeon]"), num(8), tag("[disable exp]"),
				tag("[dungeon type]"), str("endkeeper of order"), tag("[exclude gold drop]")},
		)}
	}
	mazes, err := projectOrderMazes(1, source(maze(1_000, 12, 22)))
	if err != nil || len(mazes) != 2 {
		t.Fatalf("got %d variants: %v", len(mazes), err)
	}
	for i, m := range mazes {
		d := m.dungeon
		if d.MazeIndex != byte(i) || d.Rooms[0].ID != uint32(11+i) || m.target != uint32(21+i) ||
			!d.NoExperience || !d.FatigueStartOnly || !d.ExcludeGoldDrop || d.EntryFatigue != 8 {
			t.Errorf("maze %d lost its objective or global flags", i)
		}
	}
	for _, bad := range [][]pvf.Token{nil, maze(0, 12, 22), maze(1_001, 12, 22), maze(1_000, 12, 0)} {
		if _, err := projectOrderMazes(1, source(bad)); err == nil {
			t.Error("accepted an incomplete or malformed maze set")
		}
	}
}

func TestOrderRoomNeedsUniqueMatchingBoss(t *testing.T) {
	row := []pvf.Token{num(99), num(1), num(0), num(10), num(20), num(0), num(1), num(1), str("[boss]")}
	room := Room{Source: Script{Cells: append([]pvf.Token{tag("[monster]")}, row...)}}
	if err := populateOrderRoom(&room, 145, 98); err == nil {
		t.Error("accepted a different boss")
	}
	if err := populateOrderRoom(&room, 145, 99); err != nil {
		t.Fatal(err)
	}
	room.Source.Cells = append(room.Source.Cells, row...)
	if err := populateOrderRoom(&room, 145, 99); err == nil {
		t.Error("accepted two bosses for a single death objective")
	}
}

func TestOrderEntryCosts(t *testing.T) {
	materials, err := orderTransMaterials([]pvf.Token{
		tag("[trans material list]"),
		tag("[default index]"), num(11), tag("[list]"), num(12), num(13), num(12), tag("[/list]"),
		tag("[default index]"), num(21), tag("[list]"), num(22), num(21), tag("[/list]"),
		tag("[/trans material list]"),
		tag("[booster trans material list]"),
		tag("[default index]"), num(11), tag("[list]"), num(99), tag("[/list]"),
		tag("[/booster trans material list]"),
	})
	if err != nil {
		t.Fatal(err)
	}
	tables := orderEntryTables{materials: materials}
	cells := []pvf.Token{
		tag("[required item with trans]"),
		tag("[cost]"), tag("[default]"), num(11), num(7),
		tag("[discount]"), str("pcroom"), num(2), tag("[/discount]"), tag("[/cost]"),
		tag("[cost]"), tag("[default]"), num(21), num(3), tag("[/cost]"),
		tag("[/required item with trans]"),
		tag("[reward multiple info]"), num(3), num(12),
	}
	costs, err := tables.costs(cells)
	if err != nil || len(costs) != 2 || costs[0].Count != 7 || costs[1].Count != 3 ||
		!slices.Equal(costs[0].Items, []uint32{12, 13, 11}) || !slices.Equal(costs[1].Items, []uint32{22, 21}) ||
		costs[0].Discounts["pcroom"] != 2 || len(costs[1].Discounts) != 0 {
		t.Fatalf("unexpected entry costs %+v: %v", costs, err)
	}
	for _, extra := range [][]pvf.Token{
		{tag("[multiplier]"), num(2)},
		{tag("[discount]"), str("pcroom"), num(3), tag("[/discount]")},
	} {
		if _, err := tables.costs(slices.Insert(slices.Clone(cells), 5, extra...)); err == nil {
			t.Error("accepted unsupported or duplicate material rules")
		}
	}
	for _, items := range [][]uint32{nil, {12, 21}} {
		tables.materials[21] = items
		if _, err := tables.costs(cells); err == nil {
			t.Error("accepted missing or overlapping materials")
		}
	}
}

func TestOrderEntryFame(t *testing.T) {
	tables := orderEntryTables{fame: [][]pvf.Token{{
		tag("[dungeon index]"), num(10), tag("[difficult]"), str("normal"), num(100),
		str("expert"), num(101), tag("[/difficult]"),
	}}}
	for _, id := range []uint32{10, 11} {
		if _, err := tables.minimumFame(id); err == nil {
			t.Error("accepted differing or missing fame gates")
		}
	}
}

func TestEndkeeperRetainedPasses(t *testing.T) {
	source := func(entries ...pvf.Token) []pvf.Token {
		return slices.Concat([]pvf.Token{
			tag("[freepass item]"), num(31), num(1), num(0), tag("[/freepass item]"),
			tag("[endkeeper of order inf freepass item]"),
		}, entries, []pvf.Token{tag("[/endkeeper of order inf freepass item]")})
	}
	passes, err := endkeeperRetainedPasses(source(num(10), num(1), num(0), num(9), num(1), num(0)))
	if err != nil || !slices.Equal(passes, []uint32{10, 9}) {
		t.Fatalf("unexpected retained passes %v: %v", passes, err)
	}
	for _, bad := range [][]pvf.Token{
		{num(10), num(1)}, {num(0), num(1), num(0)}, {num(10), num(2), num(0)},
		{num(10), num(1), num(1)}, {num(10), num(1), str("0")},
	} {
		if _, err := endkeeperRetainedPasses(source(bad...)); err == nil {
			t.Errorf("accepted malformed pass %v", bad)
		}
	}
}

func checkOrderEntry(t *testing.T, d Dungeon) {
	t.Helper()
	if d.MinimumFame != 13632 || d.MinimumFatigue != 1 || d.EntryFatigue != 8 {
		t.Errorf("dungeon %d fame=%d fatigue=%d/%d", d.ID, d.MinimumFame, d.MinimumFatigue, d.EntryFatigue)
	}
	type expectedCost struct {
		item, count, first uint32
		options            int
	}
	var expected []expectedCost
	var free uint32
	var discounts map[string]uint32
	var passes []uint32
	switch d.ID {
	case 100005014:
		expected = []expectedCost{{10362429, 49, 490037503, 69}}
		free = 30
		discounts = map[string]uint32{"pcroom": 5, "arad pass": 5}
		passes = []uint32{490043310}
	case 100005067:
		expected = []expectedCost{{10419202, 3, 10420537, 14}, {10362429, 350, 490037503, 69}}
	case 100005068:
		expected = []expectedCost{{10419203, 3, 10421494, 24}, {10362429, 750, 490037503, 69}}
	}
	if d.FreeEntryClearCount != free || len(d.EntryCosts) != len(expected) {
		t.Fatalf("dungeon %d free threshold=%d costs=%d", d.ID, d.FreeEntryClearCount, len(d.EntryCosts))
	}
	for i, w := range expected {
		c := d.EntryCosts[i]
		if c.Item != w.item || c.Count != w.count || len(c.Items) != w.options ||
			c.Items[0] != w.first || c.Items[len(c.Items)-1] != w.item || !maps.Equal(c.Discounts, discounts) ||
			!slices.Equal(c.RetainedPasses, passes) {
			t.Fatalf("unexpected cost %d for dungeon %d: %+v", i, d.ID, c)
		}
	}
}

func TestCNOrderDungeons(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if filename == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to a merged CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	d, err := ImportOrderDungeons(a)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		id, index, weight, room, boss uint32
		count, bossRow                int
	}{
		{100005014, 0, 992857, 100016614, 109019266, 13, 11},
		{100005014, 1, 7143, 100016615, 109019266, 13, 11},
		{100005067, 0, 1000000, 100001016, 109008634, 23, 22},
		{100005068, 0, 990000, 100001016, 109008634, 23, 22},
		{100005068, 1, 9143, 100001016, 109008634, 23, 22},
		{100005068, 2, 857, 100001016, 109008634, 23, 22},
	}
	if len(d.Dungeons) != len(want) {
		t.Fatalf("got %d mazes, want %d", len(d.Dungeons), len(want))
	}
	for i, w := range want {
		v := d.Dungeons[i]
		checkOrderEntry(t, v)
		if v.ID != w.id || uint32(v.MazeIndex) != w.index || v.MazeWeight != w.weight || v.QuestID != 0 ||
			v.Basis != 145 || v.MinimumLevel != 115 || v.EntryFatigue != 8 || !v.FatigueStartOnly ||
			!v.NoExperience || v.ExcludeGoldDrop != (w.id != 100005014) || len(v.Rooms) != 1 {
			t.Fatalf("incorrect dungeon metadata for %d maze %d", w.id, w.index)
		}
		r := v.Rooms[0]
		if r.ID != w.room || len(r.Monsters) != w.count || r.Monsters[w.bossRow].Template != w.boss ||
			r.Monsters[w.bossRow].Rank != 3 || r.Monsters[w.bossRow].Level != 145 {
			t.Errorf("unexpected spawns for %d maze %d", w.id, w.index)
		}
	}
	g := Gameplay{Source: d.Source, Monsters: map[uint32]MonsterDefinition{}, Items: map[uint32]Item{}}
	kept, skipped, err := g.ImportDungeonGameplay(a, d)
	if err != nil || len(skipped) != 0 || len(kept.Dungeons) != len(want) {
		t.Fatalf("incomplete order dungeon gameplay: %v %v", skipped, err)
	}
}
