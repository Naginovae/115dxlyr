package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDreamTower567Channel(t *testing.T) {
	p, src, d := os.Getenv("DNF_TEST_CONQUEST_CACHE"), os.Getenv("DNF_TEST_DREAM_SOURCE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if p == "" || src == "" || d == "" {
		t.Skip("real source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportDreamTower567(a, src)
	if e != nil {
		t.Fatal(e)
	}
	wc, e := catalog.LoadWorld(filepath.Join(d, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	qc, e := catalog.LoadQuests(filepath.Join(d, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	table, e := world.LoadChannelTownTable(a, &wc)
	if e != nil {
		t.Fatal(e)
	}
	course := dreamCourse567(r)
	courses := conquestDirectory{100: course}
	base := localRaidSeed(t)
	_, raids, e := withLocalRaids(base, table, &wc, &qc, courses)
	if e != nil {
		t.Fatal(e)
	}
	if !raids.enabled(100) {
		t.Fatalf("current channel100 not available row=%d town=%+v admission=%+v", base.LocalChannelRows()[100], table.Rooms[100], table.Admissions[100])
	}
	store, role := soloStore(t)
	for _, fl := range r.Floors {
		t.Run(string(rune(64+fl.Level)), func(t *testing.T) {
			town := &world.Session{Store: store, Role: role, Catalog: &wc, Transient: true, Position: characters.Position{Town: 208, Area: 1, X: 600, Y: 250}}
			c := conquestClient{course: course, role: &role, town: town, key: gamewire.RaidKey(uint16(role.ID), 2, 62)}
			s := conquestSession{}
			now := time.Now()
			if ps, e := s.handle(now, c, 2282, nil); e != nil || len(ps) != 1 || len(ps[0].Body) != 279 {
				t.Fatalf("town sync %v", e)
			}
			party := make([]byte, 48)
			party[2] = 3
			copy(party[6:], "abc")
			party[9], party[18] = 4, 32
			binary.LittleEndian.PutUint32(party[33:], fl.Dungeon.ID)
			if _, e = s.handle(now, c, 12, party); e != nil {
				t.Fatal(e)
			}
			b := make([]byte, 16)
			binary.LittleEndian.PutUint64(b, 30)
			if _, e = s.handle(now, c, 2285, b); e != nil {
				t.Fatal(e)
			}
			now = now.Add(3 * time.Second)
			if _, e = s.onTime(now, c); e != nil || s.scene == nil {
				t.Fatalf("scene %v", e)
			}
			if _, e = s.handle(now, c, 2283, make([]byte, 72)); e == nil {
				t.Fatal("forged score accepted")
			}
			loadAndKill := func() {
				if _, e = s.scene.Handle(37, make([]byte, 16)); e != nil {
					t.Fatal(e)
				}
				for i, m := range s.scene.Room.Monsters {
					if m.Team == 0 {
						continue
					}
					death := make([]byte, 64)
					binary.LittleEndian.PutUint16(death, uint16(4096+i))
					if _, e = s.scene.Handle(39, death); e != nil {
						t.Fatal(e)
					}
					if _, e = s.killed(now, c, uint16(4096+i)); e != nil {
						t.Fatal(e)
					}
				}
			}
			loadAndKill()
			for _, boss := range fl.Bosses {
				var dest [2]byte
				for _, room := range fl.Dungeon.Rooms {
					for _, m := range room.Monsters {
						if m.Template == boss {
							dest = [2]byte{room.X, room.Y}
						}
					}
				}
				from := [2]byte{s.scene.Room.X, s.scene.Room.Y}
				if from == dest {
					continue
				}
				prev := map[[2]byte][2]byte{from: from}
				q := [][2]byte{from}
				for len(q) > 0 {
					u := q[0]
					q = q[1:]
					for edge := range fl.Exits {
						if edge.From == u {
							if _, has := prev[edge.To]; !has {
								prev[edge.To] = u
								q = append(q, edge.To)
							}
						}
					}
				}
				if _, ok := prev[dest]; !ok {
					t.Fatalf("boss %d unreachable from %v to %v", boss, from, dest)
				}
				var path [][2]byte
				for x := dest; x != from; x = prev[x] {
					path = append(path, x)
				}
				for i := len(path) - 1; i >= 0; i-- {
					move := make([]byte, 128)
					move[0], move[1] = path[i][0], path[i][1]
					if _, e = s.scene.Handle(45, move); e != nil {
						t.Fatalf("move %v -> %v %v", from, path[i], e)
					}
					loadAndKill()
				}
			}
			if s.dream.Phase != 3 {
				t.Fatalf("floor %d not finished %+v", fl.Level, s.dream)
			}
			if _, e = s.handle(now, c, 2283, make([]byte, 72)); e != nil {
				t.Fatal(e)
			}
			records, e := store.DreamMonthly567(t.Context(), role.ID, now)
			if e != nil || len(records) != int(fl.Level) {
				t.Fatal("monthly result")
			}
		})
	}
}
