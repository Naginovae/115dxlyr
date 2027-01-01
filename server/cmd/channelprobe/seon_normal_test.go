package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func TestSeonNormalPermissions(t *testing.T) {
	qs := []characters.QuestState{
		{ID: 21194, Status: "accepted"},
		{ID: 21221, Status: "completed"},
		{ID: 21237, Status: "completed", Remaining: 1},
		{ID: 21195, Status: "completed"},
	}
	check := func(want ...uint32) {
		t.Helper()
		b := seonPermissions(seonUnlockedGates(qs))
		if len(b) != 2+5*len(want) || int(binary.LittleEndian.Uint16(b)) != len(want) {
			t.Fatalf("wrong N5 count/size: %x", b)
		}
		for i, id := range want {
			if binary.LittleEndian.Uint32(b[2+5*i:]) != id || b[6+5*i] != 4 {
				t.Fatalf("wrong dungeon/tier in N5: %x", b)
			}
		}
	}
	check(100003308, 100003309)
	// Refuse normal entry before inventory access even if a locked map
	// is requested directly.
	town := &world.Session{Position: characters.Position{Town: 168, Area: 5}}
	if _, err := selectSeonNormal(nil, 1, catalog.Dungeons{}, seonNormalRequest(100003306, 0), town, 115, qs); err == nil {
		t.Fatal("accepted a dungeon with an incomplete gate quest")
	}
	qs[0].Status = "completed"
	qs[2].Remaining = 0
	check(100003306, 100003307, 100003308, 100003309, 100003310, 100003311)
	qs = nil
	check()
}

func seonNormalRequest(id uint32, tier byte) []byte {
	b := make([]byte, 32)
	binary.LittleEndian.PutUint32(b, id)
	b[4], b[9], b[10] = tier, 255, 255
	return b
}

func TestSeonNormalAdmission(t *testing.T) {
	d := catalog.Dungeon{
		ID: 100003308, MazeIndex: 2, MinimumLevel: 110, NoFatigue: true,
		Rooms: []catalog.Room{{ID: 1}},
		Source: catalog.Script{Cells: []pvf.Token{
			{Type: 3, Text: "[dungeon type]"}, {Type: 6, Text: "seon normal"},
			{Type: 3, Text: "[difficulty level]"}, {Value: 1}, {Value: 1}, {Value: 0}, {Value: 1}, {Value: 1},
		}},
	}
	ds := catalog.Dungeons{Dungeons: []catalog.Dungeon{d}}
	req := seonNormalRequest(d.ID, 4)
	denied := func(b []byte, level byte, town, area, fame uint32) {
		t.Helper()
		if _, err := chooseSeonNormal(ds, b, level, town, area, fame); err == nil {
			t.Fatalf("accepted %x level %d gate %d/%d fame %d", b, level, town, area, fame)
		}
	}
	denied(req[:31], 115, 168, 6, 20528)
	denied(req, 109, 168, 6, 20528)
	denied(req, 110, 167, 6, 20528)
	denied(req, 110, 168, 5, 20528)
	denied(req, 110, 168, 6, 20527)
	denied(seonNormalRequest(d.ID, 2), 115, 168, 6, 20528)
	denied(seonNormalRequest(d.ID, 5), 115, 168, 6, 20528)
	denied(seonNormalRequest(d.ID, 255), 115, 168, 6, 20528)
	req[16] = 1
	denied(req, 115, 168, 6, 20528)
	req[16] = 0
	got, err := chooseSeonNormal(ds, req, 110, 168, 6, 20528)
	if err != nil || got.Difficulty != 4 || got.MazeIndex != 2 || ds.Dungeons[0].Difficulty != 0 {
		t.Fatalf("admission returned tier %d maze %d: %v", got.Difficulty, got.MazeIndex, err)
	}
	s, err := tutorial.NewQuestDungeon(got, 1)
	if err != nil {
		t.Fatal(err)
	}
	req[4] = 0
	if _, err := s.Handle(16, req); err == nil || s.Active {
		t.Fatal("session accepted a different difficulty")
	}
	req[4], req[5] = 4, 1
	if _, err := s.Handle(16, req); err == nil || s.Active {
		t.Fatal("session accepted an unsupported option")
	}
	req[5] = 0
	ds.Dungeons[0].QuestID = 7
	denied(req, 115, 168, 6, 20528)
	ds.Dungeons[0].QuestID = 0
	ds.Dungeons[0].Source.Cells[1].Text = "story"
	denied(req, 115, 168, 6, 20528)
}

func TestSeonNormalCN(t *testing.T) {
	path := filepath.Join("..", "..", "catalogs", "cn-permanent", "quest-dungeons.json")
	if d := os.Getenv("DNF_TEST_CATALOG_DIR"); d != "" {
		path = filepath.Join(d, "quest-dungeons.json")
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("CN dungeon catalog unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	var ds catalog.Dungeons
	if err := json.Unmarshal(raw, &ds); err != nil {
		t.Fatal(err)
	}
	var g *catalog.Gameplay
	if path := os.Getenv("DNF_TEST_GAMEPLAY"); path != "" {
		game, err := catalog.LoadGameplay(path, ds.Source.Checksum)
		if err != nil {
			t.Fatal(err)
		}
		g = &game
	}
	for id := uint32(100003306); id <= 100003311; id++ {
		area := 5 + (id-100003306)/2
		for tier, fame := range []uint32{14331, 14860, 15632, 17854, 20528} {
			req := seonNormalRequest(id, byte(tier))
			if _, err := chooseSeonNormal(ds, req, 110, 168, area, fame-1); err == nil {
				t.Fatalf("%d tier %d accepted insufficient fame", id, tier)
			}
			if _, err := chooseSeonNormal(ds, req, 110, 168, area, fame); err != nil {
				t.Fatalf("%d tier %d: %v", id, tier, err)
			}
			var seen [3]bool
			for _, route := range ds.Dungeons {
				if route.ID != id || route.QuestID != 0 {
					continue
				}
				subset := catalog.Dungeons{Dungeons: []catalog.Dungeon{route}}
				d, err := chooseSeonNormal(subset, req, 110, 168, area, fame)
				if err != nil || d.MazeIndex >= 3 || seen[d.MazeIndex] || d.MinimumFame != fame || d.NoFatigue || d.FatigueStartOnly {
					t.Fatalf("%d tier %d maze %d: invalid route or admission: %v", id, tier, route.MazeIndex, err)
				}
				seen[d.MazeIndex] = true
				// Exercise the complete C16 wire path without opening a save.
				d.NoFatigue = true
				s, err := tutorial.NewQuestDungeon(d, 1)
				if err != nil {
					t.Fatal(err)
				}
				out, err := s.Handle(16, req)
				if err != nil || len(out) != 3 || out[0].ID != 16 || out[1].ID != 28 || out[2].ID != 29 {
					t.Fatalf("%d tier %d start: %v", id, tier, err)
				}
				b := out[1].Body
				if b[4] != byte(tier) || b[7] != route.MazeIndex || [2]byte{b[8], b[9]} != route.Boss || [2]byte(out[2].Body[:2]) != route.Start {
					t.Fatalf("%d tier %d maze %d wrong N28/N29: %x", id, tier, route.MazeIndex, b)
				}
				if g != nil {
					checkSeonRewards(t, *g, d)
				}
			}
			if seen != [3]bool{true, true, true} {
				t.Fatalf("%d tier %d missing route: %v", id, tier, seen)
			}
		}
	}
}

func checkSeonRewards(t *testing.T, g catalog.Gameplay, d catalog.Dungeon) {
	t.Helper()
	if gold, err := g.ClearCardGold(d); err != nil || gold == 0 {
		t.Fatalf("clear gold %d: %v", gold, err)
	}
	item, err := g.FreeClearCard(d)
	if def, ok := g.Items[item]; err != nil || !ok || item == 0 || def.Stackable {
		t.Fatalf("invalid clear card equipment %d: %v", item, err)
	}
	xp, err := g.ClearExperience(d)
	if err != nil || xp == 0 {
		t.Fatalf("clear experience %d: %v", xp, err)
	}
	for _, room := range d.Rooms {
		if [2]byte{room.X, room.Y} != d.Boss {
			continue
		}
		for _, m := range room.Monsters {
			if m.Rank != 3 {
				continue
			}
			if _, err := g.RollMonsterRewardsInDungeon(m, d.Difficulty, true, d); err != nil {
				t.Fatal(err)
			}
			monster, err := g.MonsterXPAtDifficulty(m, d.Difficulty)
			if err != nil || monster == 0 {
				t.Fatalf("boss experience %d: %v", monster, err)
			}
			if d.Difficulty != 0 {
				normal := d
				normal.Difficulty = 0
				base, _ := g.MonsterXP(m)
				clear, _ := g.ClearExperience(normal)
				if monster <= base || xp <= clear {
					t.Fatalf("tier %d still receiving normal XP", d.Difficulty)
				}
			}
			return
		}
	}
	t.Fatalf("missing boss for %d maze %d", d.ID, d.MazeIndex)
}
