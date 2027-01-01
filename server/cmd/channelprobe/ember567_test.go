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

func TestEmber567Channel(t *testing.T) {
	p, src, d := os.Getenv("DNF_TEST_CONQUEST_CACHE"), os.Getenv("DNF_TEST_EMBER_SOURCE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if p == "" || src == "" || d == "" {
		t.Skip("real source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportEmber567(a, src)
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
	course := emberCourse567(r)
	courses := conquestDirectory{130: course}
	base := localRaidSeed(t)
	_, raids, e := withLocalRaids(base, table, &wc, &qc, courses)
	if e != nil {
		t.Fatal(e)
	}
	if !raids.enabled(130) {
		t.Fatalf("actual legacy directory row=%d room=%+v admission=%+v; no advertised live channel until matching current directory supplied", base.LocalChannelRows()[130], table.Rooms[130], table.Admissions[130])
	}
	for _, bonus := range []bool{false, true} {
		var g catalog.EmberRoute567
		for _, v := range r.Routes {
			if (v.Bonus != 0) == bonus {
				g = v
				break
			}
		}
		rr := *r
		rr.Routes = []catalog.EmberRoute567{g}
		course := emberCourse567(&rr)
		store, role := soloStore(t)
		town := &world.Session{Store: store, Role: role, Catalog: &wc, Transient: true, Position: characters.Position{Town: 255, Area: 1, X: 700, Y: 280}}
		c := conquestClient{course: course, role: &role, town: town, key: gamewire.RaidKey(uint16(role.ID), 2, 62)}
		s := conquestSession{}
		now := time.Now()
		party := make([]byte, 48)
		party[2] = 3
		copy(party[6:], "abc")
		party[9], party[18] = 4, 47
		ps, e := s.handle(now, c, 12, party)
		if e != nil || len(ps) < 4 || town.Position.Area != 2 {
			t.Fatalf("lobby %v %+v", e, ps)
		}
		if len(ps[0].Body) != 143 || ps[0].Body[133] != 98 {
			t.Fatalf("party counter shape %d", len(ps[0].Body))
		}
		b := make([]byte, 16)
		binary.LittleEndian.PutUint64(b, 40)
		if _, e = s.handle(now, c, 2285, b); e != nil {
			t.Fatal(e)
		}
		if _, e = s.onTime(now.Add(3*time.Second), c); e != nil || s.scene == nil {
			t.Fatalf("scene %v", e)
		}
		now = now.Add(3 * time.Second)
		for i, dg := range g.Dungeons {
			if i > 0 {
				cross := make([]byte, 48)
				binary.LittleEndian.PutUint32(cross[1:], dg)
				if _, e = s.handle(now, c, 2062, cross); e != nil {
					t.Fatal(e)
				}
			}
			if s.scene.Dungeon.ID != dg || s.scene.Room.ID != rr.Stages[dg].Rooms[0].ID {
				t.Fatal("wrong stage")
			}
			if _, e = s.scene.Handle(37, make([]byte, 16)); e != nil {
				t.Fatal(e)
			}
			if i > 0 {
				card := make([]byte, 8)
				card[0] = 3
				binary.LittleEndian.PutUint32(card[2:], s.ember.Candidates[0])
				if _, e = s.handle(now, c, 2471, card); e != nil {
					t.Fatal(e)
				}
			}
			death := make([]byte, 64)
			binary.LittleEndian.PutUint16(death, 4096)
			if _, e = s.scene.Handle(39, death); e != nil {
				t.Fatal(e)
			}
			if _, e = s.killed(now, c, 4096); e != nil {
				t.Fatal(e)
			}
		}
		if s.ember.Phase != characters.EmberSucceeded567 {
			t.Fatal("clear not persisted")
		}
		if _, e = s.handle(now, c, 46, make([]byte, 16)); e != nil {
			t.Fatal(e)
		}
		if _, e = s.handle(now, c, 46, make([]byte, 16)); e != nil {
			t.Fatal(e)
		}
		items, e := store.Items(t.Context(), role.ID)
		if e != nil {
			t.Fatal(e)
		}
		var n, marker uint32
		for _, item := range items {
			if item.Template == r.Booster {
				n += item.Quantity
			}
			if item.Template == r.Currency {
				marker += item.Quantity
			}
		}
		want := uint32(1)
		if bonus {
			want = 2
		}
		if n != want || marker != 1 {
			t.Fatalf("wrong rewards %d/%d", n, marker)
		}
	}
}
