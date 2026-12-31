package main

import (
	"encoding/binary"
	"os"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

func conquestEventSession(rule catalog.Conquest, stage int, d catalog.Dungeon) *conquestSession {
	scene := &tutorial.Session{Raid: true, Active: true, Actor: 214, Role: 214, Dungeon: d, Room: d.Rooms[0]}
	scene.SetLegionLife("conquest-214", int(rule.CoinLimit), false)
	scene.Loaded = true
	s := &conquestSession{course: &conquestCourse{rule: rule}, owner: 214, paid: true, scene: scene, phase: conquestPlaying, stage: stage,
		view: gamewire.ConquestState{Content: rule.Content, Floor: uint32(stage)}}
	s.setupEvents()
	s.stageEvents()
	return s
}

func TestConquestEventCatalog(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("requires a CN conquest script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rules, err := catalog.ImportConquest(a)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	r := rules[26]
	if len(r.Stages) != 3 {
		t.Fatal("missing temple stages")
	}
	for i, stage := range r.Stages[:2] {
		for _, d := range stage.Mazes {
			s := conquestEventSession(r, i, d)
			if len(s.view.Temple.Main) != 4 || len(s.view.Temple.Bosses) != 3+i {
				t.Fatalf("invalid temple phase %d board", i)
			}
			if i == 1 && (len(s.view.Temple.Bonus) != 2 || len(s.view.Temple.Supports) != 3) {
				t.Fatal("missing supports")
			}
			out, err := s.eventLoad(now)
			if err != nil || len(out) == 0 || out[0].ID != 2613 {
				t.Fatalf("missing N2613 for %d/%d: %v", i, d.MazeIndex, err)
			}
			seen := map[int32]bool{}
			for _, room := range d.Rooms {
				s.scene.Room = room
				for index, g := range r.TempleSummons[room.ID] {
					kind := r.TempleObjectTypes[g.Object]
					if kind < 25 || kind > 30 || !s.templeGroupAvailable(room, g) {
						continue
					}
					seen[kind] = true
					req := gamewire.ConquestCommand{Content: 26, X: int32(room.X), Y: int32(room.Y), Group: int32(index), ID: room.ID}
					id := uint16(2269)
					if g.Vote {
						raw := make([]byte, 64)
						raw[1], raw[5], raw[9], raw[13], raw[37] = byte(kind-26), 1, room.X, room.Y, byte(index)
						binary.LittleEndian.PutUint32(raw[17:], room.ID)
						id = 2272
						req, err = gamewire.DecodeConquestCommand(id, raw)
						if err != nil {
							t.Fatal(err)
						}
					}
					out, err = s.eventCommand(now, id, req)
					if err != nil || len(out) < 3 || out[len(out)-2].ID != 2194 || out[len(out)-1].ID != 2613 || g.Vote && (len(out) != 6 || out[3].ID != 2620) {
						t.Fatalf("stage %d maze %d type %d summon error: %v", i, d.MazeIndex, kind, err)
					}
					actors := s.scene.Room.Monsters
					if len(actors) <= len(room.Monsters) {
						t.Fatal("no event actor appended")
					}
					found := false
					for _, m := range actors[len(room.Monsters):] {
						if templeMajor(r, m.Template) == int(kind-25) {
							found = true
							s.eventKill(m.Template)
							if !s.view.MajorKilled[kind-25] {
								t.Fatalf("type %d was not credited", kind)
							}
						}
					}
					if !found {
						t.Fatalf("type %d has no corresponding major actor", kind)
					}
				}
			}
			want := [][]int32{{25, 27, 28}, {26, 29, 30}}[i]
			for _, kind := range want {
				if !seen[kind] {
					t.Fatalf("stage %d maze %d missing active type %d", i, d.MazeIndex, kind)
				}
			}
		}
	}
	lib := rules[35]
	if len(lib.Rotations) == 0 || len(lib.NamedKillBuffs) != 2 {
		t.Fatal("missing library rotations or buffs")
	}
	for i, rotation := range lib.Rotations {
		d := lib.RouteAt(i)[0].Mazes[0]
		s := conquestEventSession(lib, 0, d)
		copy(s.view.NamedMonsters[:], rotation)
		for _, room := range d.Rooms {
			s.scene.Room = room
			xy := [2]byte{room.X, room.Y}
			slot := slices.Index(lib.BuffPositions, xy)
			if slot < 0 {
				continue
			}
			slot /= 2
			req := gamewire.ConquestCommand{Content: 35, ID: lib.BookMonsters[rotation[slot+1]], X: 600, Y: 350}
			out, err := s.eventCommand(now, 2372, req)
			if err != nil || len(out) != 1 || out[0].ID != 2194 {
				t.Fatalf("rotation %d book %d: %v", i, slot, err)
			}
		}
	}
}

func TestConquestSummonRevisit(t *testing.T) {
	now := time.Now()
	base := make([]catalog.Monster, 1, 6)
	base[0] = catalog.Monster{Template: 177, Level: 120}
	room := catalog.Room{ID: 900, X: 4, Y: 1, Monsters: base}
	d := catalog.Dungeon{Boss: [2]byte{4, 1}, Rooms: []catalog.Room{room}}
	r := catalog.Conquest{Content: 26, SummonLevel: 145, TempleMajor: map[string]uint32{"Camirak": 50}, TempleAliases: map[uint32]uint32{51: 50},
		TempleMorale: map[uint32][2]uint32{50: {1, 20}}, TempleObjectTypes: map[uint32]int32{27: 25},
		TempleSummons: map[uint32][]catalog.ConquestSummon{900: {{Object: 27, Monsters: []catalog.ConquestSpawn{{Template: 51, X: 777, Y: 320}, {Template: 59, X: 800, Y: 350}}}}}}
	s := conquestEventSession(r, 0, d)
	req := gamewire.ConquestCommand{Content: 26, ID: 900, X: 4, Y: 1}
	fake := req
	fake.ID = 901
	if _, err := s.eventCommand(now, 2269, fake); err == nil {
		t.Fatal("accepted wrong map")
	}
	if _, err := s.eventCommand(now, 2269, req); err != nil {
		t.Fatal(err)
	}
	if n := len(s.scene.Room.Monsters); n != 3 || base[:3][1].Template != 0 || len(s.scene.Dungeon.Rooms[0].Monsters) != 1 {
		t.Fatal("catalog mutated")
	}
	if s.scene.Room.Monsters[1].Rank != 3 || s.scene.Room.Monsters[1].Row != 1 {
		t.Fatal("invalid Camirak alias")
	}
	if out, err := s.eventCommand(now, 2269, req); err != nil || len(out) != 1 || out[0].ID != 2269 {
		t.Fatal("group replayed")
	}
	s.scene.Dead = map[uint16]bool{4097: true}
	s.eventKill(51)
	if !s.view.MajorKilled[0] || s.view.MoraleLevel != 5 || s.view.MoraleExp != 20 {
		t.Fatal("canonical kill lost")
	}
	s.scene.Room = room
	out, err := s.eventLoad(now)
	if err != nil || len(out) != 2 || out[1].ID != 2194 || out[1].Body[0] != 1 ||
		binary.LittleEndian.Uint32(out[1].Body[3:]) != 4098 || len(s.scene.Room.Monsters) != 3 {
		t.Fatal(out, err)
	}
	if out, err := s.eventLoad(now); err != nil || len(out) != 1 {
		t.Fatal("duplicate summon on load replay")
	}
}

func TestConquestSupportConsumption(t *testing.T) {
	now := time.Now()
	r := catalog.Conquest{Content: 26, CoinLimit: 8, TempleCards: [][]uint32{{1}, {3}, {7}, {10, 11}}, TempleSubCards: []uint32{15}}
	s := conquestEventSession(r, 1, catalog.Dungeon{Rooms: []catalog.Room{{ID: 555}}})
	s.view.Temple.Supports = []gamewire.ConquestTempleObject{{Type: 16, State: 1}}
	s.view.Temple.Bonus = []gamewire.ConquestTempleObject{{Type: 22, State: 1}, {Type: 23, State: 1}}
	req := gamewire.ConquestCommand{Content: 26, Index: 16}
	out, err := s.eventCommand(now, 2270, req)
	if err != nil || out[0].Body[0] != 1 || s.bonusCoins != 2 || s.view.RemainingCoins != 10 || s.view.MoraleLevel != 7 {
		t.Fatal(out, err)
	}
	out, err = s.eventCommand(now, 2270, req)
	if err != nil || out[0].Body[0] != 0 || s.bonusCoins != 2 {
		t.Fatal("support consumed twice")
	}
	if s.consumeSupport(22) || s.consumeSupport(23) {
		t.Fatal("accepted locked bonus support")
	}
	s.view.VeroroState, s.view.MajorKilled[5] = 2, true
	effect := s.view.Temple.Main[3].Effect
	if !s.consumeSupport(22) || !s.consumeSupport(23) || s.view.Temple.Main[3].Effect == effect || s.view.Temple.CardAction != 2 {
		t.Fatal("bonus support failed")
	}
	s.view.Temple.Bonus = []gamewire.ConquestTempleObject{{Type: 24, State: 1}}
	if !s.consumeSupport(24) || s.view.Temple.Sub[3].Effect != 15 || s.view.Temple.CardAction != 1 {
		t.Fatal("subcard support failed")
	}
}

func TestConquestLibraryEvents(t *testing.T) {
	now := time.Now()
	r := catalog.Conquest{Content: 35, BuffPositions: [][2]byte{{2, 1}, {2, 5}, {4, 1}, {4, 5}}, BranchPositions: [][2]byte{{2, 2}, {2, 4}, {4, 2}, {4, 4}},
		BookMonsters: map[uint32]uint32{12: 14}, ScrollMonsters: []uint32{15}, NamedKillBuffs: []uint32{16, 17}}
	d := catalog.Dungeon{Basis: 145, Rooms: []catalog.Room{{ID: 100, X: 2, Y: 1}, {ID: 101, X: 4, Y: 4}}}
	s := conquestEventSession(r, 0, d)
	s.view.NamedMonsters = [3]uint32{11, 12, 13}
	req := gamewire.ConquestCommand{Content: 35, ID: 14, X: 700, Y: 351}
	if _, err := s.eventCommand(now, 2372, req); err != nil {
		t.Fatal(err)
	}
	if out, err := s.eventCommand(now, 2372, req); err != nil || len(out) != 0 {
		t.Fatal("duplicate book")
	}
	req.Index = 1
	if _, err := s.eventCommand(now, 2392, req); err == nil {
		t.Fatal("wrong buff room accepted")
	}
	req.Index = 0
	if _, err := s.eventCommand(now, 2392, req); err != nil || !s.view.BuffActive[0] {
		t.Fatal(err)
	}
	if _, err := s.eventCommand(now, 2372, req); err == nil {
		t.Fatal("book respawned after buff")
	}
	s.scene.Room = d.Rooms[1]
	s.eventLoad(now)
	if s.view.Crossroads[1] != 2 {
		t.Fatal("wrong branch position")
	}
	if _, err := s.eventCommand(now, 2372, req); err == nil {
		t.Fatal("non-scroll monster accepted")
	}
	req.ID = 15
	if _, err := s.eventCommand(now, 2372, req); err != nil {
		t.Fatal(err)
	}
	s.eventKill(12)
	if !s.view.BuffActive[2] || s.view.Buffs[2] != 16 || !s.view.NamedKilled[1] {
		t.Fatal("missing kill buff")
	}
}

func TestConquestEventTimers(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := conquestEventSession(catalog.Conquest{Content: 26, Phase1LimitSeconds: 100}, 0, catalog.Dungeon{Rooms: []catalog.Room{{ID: 1}}})
	s.view.MajorKilled[2] = true
	s.eventTimers(now)
	s.eventTimers(now.Add(2 * time.Minute))
	if elapsed := s.view.Temple.VeroroElapsed; elapsed == nil || *elapsed != 100 {
		t.Fatal("missing or unbounded Veroro timer")
	}
	s.stage = 1
	s.eventTimers(now)
	if s.view.Temple.VeroroElapsed != nil {
		t.Fatal("timer leaked into next phase")
	}
	s = conquestEventSession(catalog.Conquest{Content: 35, BossLimitSeconds: 120}, 0, catalog.Dungeon{Rooms: []catalog.Room{{ID: 1}}})
	s.view.BossDeadline = uint32(now.Unix() + 23)
	s.eventTimers(now)
	if s.view.RushGauge != 23 || s.view.RushAlert != 0 {
		t.Fatal("incorrect rush timer")
	}
	s.view.TimeAttackFailed = true
	s.eventTimers(now)
	if s.view.RushGauge != 0 || s.view.RushAlert != 1 {
		t.Fatal("missing timeout alert")
	}
}
