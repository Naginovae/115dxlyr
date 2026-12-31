package catalog

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

func TestConquestDoorPairs(t *testing.T) {
	left, right, far := [2]byte{}, [2]byte{1, 0}, [2]byte{2, 0}
	d := Dungeon{Start: left, Boss: far, Rooms: []Room{{}, {X: 1}, {X: 2}}}
	c := Conquest{}
	exits, err := conquestExits(d, nil, "BBBBEE")
	if err != nil || exits[ConquestWarp{left, right}] || !exits[ConquestWarp{far, right}] || c.checkRoute(d, exits) == nil {
		t.Fatal("one-sided door allowed", exits, err)
	}
	exits, err = conquestExits(d, []ConquestWarp{{left, far}}, "BBBBEE")
	s := ConquestStage{exits: []map[ConquestWarp]bool{exits}}
	if err != nil || c.checkRoute(d, exits) != nil || !s.AllowsMove(0, left, far) || s.AllowsMove(0, far, left) || s.AllowsMove(1, left, far) {
		t.Fatal("one-way warp", exits, err)
	}
	if _, err := conquestExits(d, nil, "BBFF"); err == nil {
		t.Fatal("truncated grid accepted")
	}
	if _, err := conquestExits(d, []ConquestWarp{{left, [2]byte{9, 9}}}, "BBFFEE"); err == nil {
		t.Fatal("invalid warp accepted")
	}
}

func TestConquestSupplement(t *testing.T) {
	row := Script{Path: "MAP/TEST.map", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte{0, 7, 0, 0, 0})), Cells: []pvf.Token{{Value: 7}}}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conquestSupplement(raw, "map/test.map"); err != nil {
		t.Fatal(err)
	}
	if _, err := conquestSupplement(raw, "map/other.map"); err == nil {
		t.Fatal("foreign map accepted")
	}
	row.Cells[0].Value++
	raw, err = json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conquestSupplement(raw, "map/test.map"); err == nil {
		t.Fatal("bad cell digest accepted")
	}
}

func TestCNConquest(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("requires a CN conquest script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	routes, err := ImportConquest(a)
	if err != nil || len(routes) != 8 {
		t.Fatalf("got %d routes, %v", len(routes), err)
	}
	maps := map[uint32]bool{}
	for _, want := range []struct {
		content, channel uint16
		counter, fame    uint32
		coins            uint16
		mazes            []int
		supplements      int
	}{
		{24, 101, 100004137, 34749, 8, []int{3, 1}, 6},
		{25, 102, 100004131, 44929, 8, []int{3}, 0},
		{26, 103, 100004134, 55950, 8, []int{6, 3, 1}, 0},
		{31, 108, 100004520, 71179, 4, []int{1, 1}, 0},
		{32, 109, 100004530, 71179, 0, []int{1, 1}, 4},
		{35, 116, 100005013, 91582, 4, []int{1}, 19},
		{36, 117, 100003630, 101853, 5, []int{3}, 22},
		{37, 122, 100005214, 108921, 5, []int{1, 1, 1, 1, 1}, 0},
	} {
		c := routes[want.content]
		if c.Content != want.content || c.Channel != want.channel || c.CounterDungeon != want.counter || c.Fame != want.fame || c.CoinLimit != want.coins || c.MinimumLevel != 115 || len(c.Stages) != len(want.mazes) || len(c.IndexedOnly) != want.supplements {
			t.Fatalf("content %d: channel %d counter %d fame %d coins %d level %d stages %d supplements %d", want.content, c.Channel, c.CounterDungeon, c.Fame, c.CoinLimit, c.MinimumLevel, len(c.Stages), len(c.IndexedOnly))
		}
		limits := [3]uint16{30, 1, 2}
		if c.Content == 32 {
			limits = [3]uint16{}
		}
		if [3]uint16{c.Fatigue, c.WeeklyEntries, c.WeeklyRewards} != limits || c.Recruiting.Town == 0 || c.Waiting.Town == 0 {
			t.Fatalf("invalid admission for %d", c.Content)
		}
		for i, s := range c.Stages {
			if len(s.Mazes) != want.mazes[i] {
				t.Fatalf("dungeon %d mazes %d", s.DungeonID, len(s.Mazes))
			}
			for j, d := range s.Mazes {
				if d.ID != s.DungeonID || int(d.MazeIndex) != j || d.Basis != 145 || d.ClearMap == 0 || d.MinimumFame != c.Fame {
					t.Fatalf("dungeon %d maze %d metadata", s.DungeonID, j)
				}
				for _, w := range s.Warps {
					if !s.AllowsMove(d.MazeIndex, w.From, w.To) {
						t.Fatalf("dungeon %d missing warp %v", d.ID, w)
					}
				}
				// Auxiliary temple cells are outside the playable door graph.
				// Traverse via the same API as the channel's room-change check.
				seen := map[[2]byte]bool{d.Start: true}
				queue := [][2]byte{d.Start}
				for len(queue) > 0 {
					from := queue[0]
					queue = queue[1:]
					for _, room := range d.Rooms {
						to := [2]byte{room.X, room.Y}
						if !seen[to] && s.AllowsMove(d.MazeIndex, from, to) {
							seen[to] = true
							queue = append(queue, to)
						}
					}
				}
				aux := map[uint32][][2]byte{100004132: {{4, 0}}, 100004133: {{0, 0}, {0, 2}}, 100004134: {{1, 0}}}
				for _, r := range d.Rooms {
					pos := [2]byte{r.X, r.Y}
					if seen[pos] == slices.Contains(aux[d.ID], pos) {
						t.Fatalf("dungeon %d maze %d unexpected reachability of %d at %v", d.ID, j, r.ID, pos)
					}
					maps[r.ID] = true
					if len(r.Source.Cells) == 0 || r.Source.Path == "" {
						t.Fatalf("missing source for %d", r.ID)
					}
					for _, m := range r.Monsters {
						if m.Template == 0 || m.Level == 0 || m.EventRow != 0 && m.EventRow != 10000 {
							t.Fatalf("invalid actor %+v at %d", m, r.ID)
						}
					}
				}
			}
		}
	}
	if len(maps) != 151 {
		t.Errorf("unique maps %d", len(maps))
	}
	t.Run("lake", func(t *testing.T) {
		c := routes[24]
		if c.TroopMaxScore != 1000 || c.TroopKillScore != 65 || c.FeverMaxScore != 1000 || c.FeverKillScore != 125 || c.Gatekeeper != 109017560 {
			t.Fatal("moon lake rules")
		}
		for _, d := range c.Stages[0].Mazes {
			for y := byte(0); y < 5; y++ {
				if !c.Stages[0].AllowsMove(d.MazeIndex, [2]byte{0, y}, [2]byte{0, y + 1}) {
					t.Fatal("moon lake transition", y)
				}
			}
			for _, r := range d.Rooms {
				if r.Y > 0 && r.Y < 5 && (len(r.Monsters) != 9 || r.Monsters[8].EventRow != 10000 || r.Monsters[8].Rank != 2) {
					t.Fatalf("encounter %d: %+v", r.ID, r.Monsters)
				}
			}
		}
	})
	t.Run("temple", func(t *testing.T) {
		c := routes[26]
		total, votes := 0, 0
		for _, groups := range c.TempleSummons {
			for _, g := range groups {
				total++
				if g.Vote {
					votes++
				}
			}
		}
		if len(c.TempleSummons) != 62 || total != 986 || votes != 96 || c.TempleAliases[109017611] != 109017604 || c.TempleMorale[109017612] != [2]uint32{0, 5} || !slices.Equal(c.TempleSubCards, []uint32{13, 14, 15}) || len(c.TempleGrids["taigo"]) != 6 || len(c.TempleGrids["ostry"]) != 6 {
			t.Fatalf("temple groups %d votes %d", total, votes)
		}
	})
	t.Run("nightmare", func(t *testing.T) {
		weekly, challenge := routes[31], routes[32]
		for _, c := range []Conquest{weekly, challenge} {
			next := c.RotationStart.Add(7 * 24 * time.Hour)
			if c.Content == 32 {
				next = c.RotationStart.AddDate(0, 1, 0)
			}
			if c.RotationIndex(next.Add(-time.Second)) != 0 || c.RotationIndex(next) != 1 || len(c.Route(next)) != 1 || c.Route(next)[0].DungeonID != c.CounterDungeon+1 || c.RouteAt(2) != nil {
				t.Fatal("rotation", c.Content)
			}
		}
		if !challenge.Stages[1].AllowsMove(0, [2]byte{2, 0}, [2]byte{3, 0}) || challenge.ActionPointKillMonster != 1000000 || challenge.ActionPointTimePenalty != -1 || challenge.ActionPointDiePenalty != -50000 || challenge.ActionPointPotionPenalty != -15000 || challenge.ActionPointHitPenalty != -40 {
			t.Fatal("challenge rules")
		}
	})
	t.Run("castle", func(t *testing.T) {
		c := routes[36]
		done := map[[2]byte]bool{{2, 0}: true, {2, 4}: true}
		if c.HiddenNamed != 109019238 || c.HiddenDisappears(done) {
			t.Fatal("early hidden removal")
		}
		done[[2]byte{4, 2}] = true
		if !c.HiddenDisappears(done) {
			t.Fatal("missing hidden removal")
		}
	})
	t.Run("rotations", func(t *testing.T) {
		lib, trial := routes[35], routes[37]
		if len(lib.Rotations) != 6 || !slices.Equal(lib.NamedKillBuffs, []uint32{109134103, 109134104}) || len(trial.Rotations) != 6 || len(trial.TrialOptions) != 7 || trial.MinCoinLimit != 2 || trial.TrialSeconds(0, false, 0) != 0 {
			t.Fatal("rotation metadata")
		}
		for i := range lib.Rotations {
			for _, r := range lib.RouteAt(i)[0].Mazes[0].Rooms {
				if k := slices.Index(lib.NamedPositions, [2]byte{r.X, r.Y}); k >= 0 && !slices.ContainsFunc(r.Monsters, func(m Monster) bool { return m.Rank == 2 && m.EventRow == 10000 && m.Template == lib.Rotations[i][k] }) {
					t.Fatal("library rotation", i, r.ID)
				}
			}
			floors := trial.RouteAt(i)
			if len(floors) != 5 || trial.Rotations[i][3] != 109019436 {
				t.Fatal("trial rotation", i)
			}
			for j := 1; j <= 4; j++ {
				monsters := floors[j].Mazes[0].Rooms[0].Monsters
				if len(monsters) != 1 || monsters[0].Rank != 3 || monsters[0].Template != trial.Rotations[i][j-1] || trial.TrialSeconds(j, false, 0) != 420 || trial.TrialSeconds(j, true, 0) != 360 || trial.TrialSeconds(j, true, 102) != 360 {
					t.Fatal("trial floor", i, j, monsters)
				}
			}
		}
	})
}
