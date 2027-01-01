package tutorial

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSeaGroundGameplay567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("actual source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	routes, e := catalog.ImportSeaRoutes567(a)
	if e != nil {
		t.Fatal(e)
	}
	g, e := catalog.ImportGameplay(a, routes.Dungeons)
	if e != nil {
		t.Fatal(e)
	}
	param, e := catalog.ReadScript(a, "n_quest/questparameter.etc")
	if e != nil {
		t.Fatal(e)
	}
	g.Rules[param.Path] = param
	for _, id := range []uint32{100005062, 100005063, 100005064, 100005065} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			var d catalog.Dungeon
			for _, v := range routes.Dungeons.Dungeons {
				if v.ID == id {
					d = v
					break
				}
			}
			if d.ID == 0 {
				t.Fatal("missing route")
			}
			var room catalog.Room
			for _, v := range d.Rooms {
				if v.ID == d.ClearMap {
					room = v
					break
				}
			}
			store, e := characters.Open(filepath.Join(t.TempDir(), "sea.sqlite"))
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			if e = store.OpenGameplay(t.Context()); e != nil {
				t.Fatal(e)
			}
			role, e := store.Create(t.Context(), "SeaGround", 0, make([]byte, 12))
			if e != nil {
				t.Fatal(e)
			}
			s := Session{Normal: true, Active: true, Loaded: true, Actor: uint16(role.ID), Role: role.ID, Store: store, Gameplay: &g, Dungeon: d, Room: room, Run: fmt.Sprintf("sea-loot-%d", id), dropRandom: &tutorialZeroRandom{}}
			var boss catalog.Monster
			for _, m := range room.Monsters {
				if m.Rank == 3 {
					boss = m
					break
				}
			}
			if boss.Template == 0 {
				t.Fatal("missing boss")
			}
			death := make([]byte, 64)
			binary.LittleEndian.PutUint16(death, uint16(4096+boss.Row))
			binary.LittleEndian.PutUint16(death[4:], s.Actor)
			if id == 100005064 {
				saved := g.MonsterExperience
				g.MonsterExperience = nil
				_, failed := s.Handle(39, death)
				g.MonsterExperience = saved
				if failed == nil || len(s.Drops) != 0 || len(s.Dead) != 0 || s.NextDrop != 0 || s.NextSceneSlot != 0 {
					t.Fatal("failed preparation retained ground reward", failed, s.Drops, s.Dead)
				}
			}
			ps, e := s.Handle(39, death)
			if e != nil || len(ps) < 2 || ps[1].ID != 38 {
				t.Fatal("C39", ps, e)
			}
			n := len(s.Drops)
			if _, e = s.Handle(39, death); e != nil || len(s.Drops) != n {
				t.Fatal("C39 repeated", e)
			}
			itemCounts := map[uint32]uint32{}
			for obj, drop := range s.Drops {
				if drop.Template == 0 {
					continue
				}
				if drop.Definition == nil {
					t.Fatal("unresolved special", drop)
				}
				itemCounts[drop.Template] += drop.Count
				req := make([]byte, 21)
				binary.LittleEndian.PutUint32(req, obj)
				pack, e := s.Handle(43, req)
				if e != nil || !s.Drops[obj].Collected || len(pack) < 3 {
					t.Fatal("C43", drop, pack, e)
				}
				before, e := store.Items(t.Context(), role.ID)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = s.Handle(43, req); e != nil {
					t.Fatal(e)
				}
				after, e := store.Items(t.Context(), role.ID)
				if e != nil || !reflect.DeepEqual(before, after) {
					t.Fatal("repeat pickup changed inventory", e)
				}
			}
			if id != 100005065 && len(itemCounts) == 0 || id == 100005065 && len(itemCounts) != 0 {
				t.Fatal("wrong source reward count", itemCounts)
			}
			for _, m := range room.Monsters {
				binary.LittleEndian.PutUint16(death, uint16(4096+m.Row))
				if _, e = s.Handle(39, death); e != nil {
					t.Fatal(e)
				}
			}
			if !s.Completed {
				t.Fatal("actual boss did not clear")
			}
			before, e := store.Items(t.Context(), role.ID)
			if e != nil {
				t.Fatal(e)
			}
			result, e := s.Handle(46, make([]byte, 64))
			if e != nil || len(result) != 3 || s.CardTemplate != 0 || s.CardGold != 0 {
				t.Fatal("C46 or unexpected generic card", result, e)
			}
			again, e := s.Handle(46, make([]byte, 64))
			if e != nil || !reflect.DeepEqual(result, again) {
				t.Fatal("repeat C46", e)
			}
			after, e := store.Items(t.Context(), role.ID)
			if e != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("settlement altered inventory", e)
			}
			t.Log("actual boss", boss.Template, "pickup counts", itemCounts)
		})
	}
}
