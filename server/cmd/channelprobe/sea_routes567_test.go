package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
	"os"
	"testing"
)

func TestSeaRoutesEntry567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("real source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportSeaRoutes567(a)
	if e != nil {
		t.Fatal(e)
	}
	// Exercise the exact startup actor import seam against all 42 real routes.
	g := catalog.Gameplay{Source: a.Snapshot(), Monsters: map[uint32]catalog.MonsterDefinition{}, Items: map[uint32]catalog.Item{}}
	ds, pending, e := g.ImportDungeonGameplay(a, r.Dungeons)
	if e != nil || len(pending) != 0 || len(ds.Dungeons) != 42 {
		t.Fatal(len(ds.Dungeons), pending, e)
	}
	r.Dungeons = ds
	t.Logf("imported %d actor definitions and %d item definitions", len(g.Monsters), len(g.Items))
	for _, d := range r.Dungeons.Dungeons {
		for _, room := range d.Rooms {
			b, e := gamewire.StartMap(room, 1234)
			if e != nil || len(b) < 41 || binary.LittleEndian.Uint32(b[32:]) != room.ID {
				t.Fatal("native N29", d.ID, d.MazeIndex, room.ID, e)
			}
		}
	}

	store, role := soloStore(t)
	town := &world.Session{Role: role, Store: store, Position: characters.Position{Town: 241, Area: 1}}
	packets, e := seaGatePackets567(r, town)
	if e != nil || len(packets) != 1 || len(packets[0].Body) != 22 || packets[0].ID != 5 {
		t.Fatal(packets, e)
	}
	b := packets[0].Body
	for i, id := range []uint32{100005062, 100005063, 100005064, 100005065} {
		if binary.LittleEndian.Uint32(b[2+i*5:]) != id || b[6+i*5] != byte(len(r.Fame[id])-1) {
			t.Fatal("wrong N5", b)
		}
	}
	for id, tiers := range r.Fame {
		for tier, fame := range tiers {
			req := seonNormalRequest(id, byte(tier))
			for _, zone := range []uint32{241, 242} {
				town.Position.Town = zone
				d, e := chooseSeaRoute567(r, town, 115, fame, req, 0)
				if e != nil || d.Difficulty != byte(tier) || d.MinimumFame != fame {
					t.Fatal(zone, id, tier, d.Difficulty, e)
				}
			}
			if fame > 0 {
				if _, e := chooseSeaRoute567(r, town, 115, fame-1, req, 0); e == nil {
					t.Fatal("low fame")
				}
			}
			if _, e := chooseSeaRoute567(r, town, 114, fame, req, 0); e == nil {
				t.Fatal("low level")
			}
			town.Position.Town = 243
			if _, e := chooseSeaRoute567(r, town, 115, fame, req, 0); e == nil {
				t.Fatal("wrong gate")
			}
			town.Position.Town = 241
		}
		if _, e := chooseSeaRoute567(r, town, 115, 999999, seonNormalRequest(id, byte(len(tiers))), 0); e == nil {
			t.Fatal("unsupported tier")
		}
	}
	// C16, C37, real map path movement and atomic costs for each four families.
	for _, id := range []uint32{100005062, 100005063, 100005064, 100005065} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			store, role := soloStore(t)
			town := &world.Session{Role: role, Store: store, Position: characters.Position{Town: 241, Area: 1}}
			tier := byte(len(r.Fame[id]) - 1)
			req := seonNormalRequest(id, tier)
			d, e := chooseSeaRoute567(r, town, 115, 999999, req, 0)
			if e != nil {
				t.Fatal(e)
			}
			s, e := tutorial.NewQuestDungeon(d, uint16(role.ID))
			if e != nil {
				t.Fatal(e)
			}
			s.Role, s.Store, s.Run, s.FatigueLimit = role.ID, store, fmt.Sprintf("sea-%d", id), role.Fatigue
			s.EntryCosts = orderEntryCosts(d, nil)
			if id == 100005063 {
				if _, e = s.Handle(16, req); e == nil || s.Active || s.FatigueUsed != 0 {
					t.Fatal("ticket-less entry accepted")
				}
				if _, e = store.GrantBagItem(t.Context(), role.ID, "sea-ticket", 10401345, 1, 999, "[material]"); e != nil {
					t.Fatal(e)
				}
			}
			if p, e := s.Handle(16, req); e != nil || !s.Active || len(p) < 3 {
				t.Fatal("C16", p, e)
			}
			want := d.EntryFatigue
			if want == 0 {
				want = d.SeaRoomFatigue567
			}
			if s.FatigueUsed != want {
				t.Fatal("wrong fatigue", s.FatigueUsed, want)
			}
			if _, e = s.Handle(16, req); e == nil {
				t.Fatal("duplicate C16")
			}
			if _, e = s.Handle(37, make([]byte, 16)); e != nil {
				t.Fatal(e)
			}
			// The same registered maze's reachable room is charged once.
			from := [2]byte{s.Room.X, s.Room.Y}
			var to [2]byte
			found := false
			for _, room := range d.Rooms {
				v := [2]byte{room.X, room.Y}
				if d.SeaAllowsMove567(from, v) {
					to = v
					found = true
					break
				}
			}
			if !found {
				t.Fatal("no exit")
			}
			for _, m := range s.Room.Monsters {
				death := make([]byte, 64)
				binary.LittleEndian.PutUint16(death, uint16(4096+m.Row))
				binary.LittleEndian.PutUint16(death[4:], uint16(role.ID))
				if _, e = s.Handle(39, death); e != nil {
					t.Fatal(e)
				}
			}
			mv := make([]byte, 128)
			mv[0], mv[1] = to[0], to[1]
			if _, e = s.Handle(45, mv); e != nil {
				t.Fatal("C45", e)
			}
			if d.EntryFatigue == 0 {
				want += d.SeaRoomFatigue567
			}
			if s.FatigueUsed != want {
				t.Fatal("second room fatigue", s.FatigueUsed, want)
			}
			// Follow the authored door graph to the actual boss; kill only declared
			// room actors and complete only the correct clear map.
			for i := 0; i < 20 && !s.Completed; i++ {
				if _, e = s.Handle(37, make([]byte, 16)); e != nil {
					t.Fatal(e)
				}
				for _, m := range s.Room.Monsters {
					death := make([]byte, 64)
					binary.LittleEndian.PutUint16(death, uint16(4096+m.Row))
					binary.LittleEndian.PutUint16(death[4:], uint16(role.ID))
					if _, e = s.Handle(39, death); e != nil {
						t.Fatal(e)
					}
				}
				if s.Completed {
					break
				}
				pos := [2]byte{s.Room.X, s.Room.Y}
				first := map[[2]byte][2]byte{pos: pos}
				q := [][2]byte{pos}
				for len(q) > 0 {
					v := q[0]
					q = q[1:]
					for _, rm := range d.Rooms {
						z := [2]byte{rm.X, rm.Y}
						if _, ok := first[z]; ok || !d.SeaAllowsMove567(v, z) {
							continue
						}
						first[z] = first[v]
						if v == pos {
							first[z] = z
						}
						q = append(q, z)
					}
				}
				next, ok := first[d.Boss]
				if !ok || next == pos {
					t.Fatal("boss not reachable", pos, d.Boss)
				}
				mv[0], mv[1] = next[0], next[1]
				if _, e = s.Handle(45, mv); e != nil {
					t.Fatal(e)
				}
			}
			if !s.Completed || s.Room.ID != d.ClearMap {
				t.Fatal("actual boss not cleared", d.ID, d.MazeIndex, s.Room.ID)
			}

		})
	}
}
