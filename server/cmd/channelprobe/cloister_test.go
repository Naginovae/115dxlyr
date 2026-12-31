package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestCloisterCN567(t *testing.T) {
	dir, path := os.Getenv("DNF_TEST_567_BASE"), os.Getenv("DNF_TEST_CLOISTER_CACHE")
	if dir == "" || path == "" {
		t.Skip("requires staged cloister and CN 56.7.15")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx := t.Context()
	w, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(err)
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	store, err := characters.Open(":memory:")
	check(err)
	defer store.Close()
	check(store.OpenWorld(ctx))
	check(store.OpenGameplay(ctx))
	check(store.OpenQuests(ctx))
	road, err := pvf.OpenInspectionCache(filepath.Join(dir, "primeval-56515.db"))
	check(err)
	defer road.Close()
	check(installRoadTown(road, &w, &q))
	base, err := pvf.OpenInspectionCache(filepath.Join(dir, "events-56715.db"))
	check(err)
	defer base.Close()
	check(catalog.ApplyQuests567(&q, base))
	var d3 catalog.Dungeon
	check(installDestiny3Town(filepath.Join(dir, "destiny3-56715.db"), &w, &q, store, &d3, true))
	c, err := loadCloister(filepath.Dir(path), &w, &q, store)
	check(err)
	if c == nil || !q.Quests[catalog.Destiny3Intro].Destiny3Active() || !q.Quests[catalog.PrimevalRoadMaterialQuest].RoadSeeking567() {
		t.Fatal("missing event")
	}
	ids := cloisterEvents(cloisterEvents([]uint16{4171}))
	if !slices.Equal(ids, []uint16{4171, 2691, 2692}) {
		t.Fatal(ids)
	}
	role, err := store.Create(ctx, "NCBook", 0, make([]byte, 12))
	check(err)
	role.Level, role.FatigueUsed, role.Fatigue = 115, 156, 156
	origin := characters.Position{Town: 38, Area: 1, X: 561, Y: 234, Return: &characters.Position{Town: 241, Area: 0, X: 383, Y: 207}}
	src := w.Source.Checksum
	check(store.SavePosition(ctx, role.ID, src, origin))
	s := &world.Session{Catalog: &w, Store: store, Role: role, Position: origin}
	move := make([]byte, 32)
	le := binary.LittleEndian
	le.PutUint32(move, catalog.CloisterTown)
	le.PutUint32(move[13:], 38)
	le.PutUint16(move[17:], 1)
	move[12], move[24] = 5, 5
	if _, e := handleEventTown(true, nil, s, 36, move); e == nil {
		t.Fatal("no intro")
	}
	if _, _, e := beginCloister(c, s, 15, make([]byte, 8), c.Weeks[0].Start); e == nil {
		t.Fatal("direct entry without introduction")
	}
	check(store.AcceptQuest(ctx, role.ID, catalog.CloisterIntro, src, 0))
	_, err = store.FinishQuest(ctx, role.ID, catalog.CloisterIntro, src, catalog.QuestReward{}, func(uint64) byte { return 115 })
	check(err)
	s.Role.Level = 109
	if _, e := handleEventTown(true, nil, s, 36, move); e == nil {
		t.Fatal("under level")
	}
	if _, _, e := beginCloister(c, s, 15, make([]byte, 8), c.Weeks[0].Start); e == nil {
		t.Fatal("underlevel direct entry")
	}
	s.Role.Level = 110
	pp, err := handleEventTown(true, nil, s, 36, move)
	check(err)
	if s.Position.Town != catalog.CloisterTown || s.Position.Area != 0 || s.Position.X != 780 || s.Position.Y != 300 || len(pp) != 3 || pp[2].ID != 24 {
		t.Fatal(s.Position)
	}
	library := s.Position
	_, err = previousEventTown(true, nil, s, nil)
	check(err)
	if !c.DirectFromSeria || s.Position != origin {
		t.Fatal("cannot start challenge directly at room book")
	}
	for i, week := range c.Weeks {
		now := week.Start.Add(time.Hour)
		// The two attempts on 56.7.15 sent the same eight zero bytes on
		// C15, then 32 bytes on C16 with only the solo markers populated.
		prep := make([]byte, 8)
		entry := make([]byte, 32)
		entry[9], entry[10] = 255, 255
		for cmd, b := range map[uint16][]byte{15: prep, 16: entry} {
			other := slices.Clone(b)
			other[0] = 1
			if !cloisterEntryRequest(c, s.Position, cmd, b) || cloisterEntryRequest(c, library, cmd, b) ||
				cloisterEntryRequest(c, characters.Position{Town: 38, Area: 0}, cmd, b) ||
				cloisterEntryRequest(c, s.Position, cmd, other) {
				t.Fatal("implicit selection routed to the wrong gate", cmd)
			}
		}
		if run, packets, e := beginCloister(c, s, 15, prep, now); e != nil || run != nil || len(packets) != 2 || le.Uint32(prep) != 0 {
			t.Fatal("implicit book gate", e)
		}
		auto, responses, e := beginCloister(c, s, 16, entry, now)
		check(e)
		if auto == nil || auto.scene.Route.Dungeon != week.Dungeon.ID || auto.scene.Room.ID != week.Dungeon.Rooms[0].ID ||
			len(responses) != 4 || responses[0].ID != 16 || responses[0].Body[0] != 1 || le.Uint32(entry) != 0 {
			t.Fatal("implicit book selection", i)
		}
		entry[16] = 1
		if cloisterEntryRequest(c, origin, 16, entry) {
			t.Fatal("book intercepted a normal quest")
		}
		if _, _, e := beginCloister(c, s, 16, entry, now); e == nil {
			t.Fatal("foreign quest using implicit selection")
		}
		if _, _, e := beginCloister(c, s, 16, entry[:8], now); e == nil {
			t.Fatal("truncated selection")
		}
		profile, e := cloisterProfilePacket(c, store, role.ID, now, nil)
		check(e)
		if profile.ID != 2401 || len(profile.Body) != 56 || int(le.Uint16(profile.Body)) != i+1 || le.Uint32(profile.Body[6:]) != 0 {
			t.Fatal(profile)
		}
		b := make([]byte, 32)
		le.PutUint32(b, 400002169)
		b[9], b[10] = 255, 255
		if _, _, e := beginCloister(c, s, 16, b, now); e == nil {
			t.Fatal("other week")
		}
		le.PutUint32(b, week.Dungeon.ID)
		_, _, err = beginCloister(c, s, 15, b[:8], now)
		check(err)
		r, out, e := beginCloister(c, s, 16, b, now)
		check(e)
		if len(out) != 4 || out[3].ID != 2402 || len(out[3].Body) != 12 {
			t.Fatal("start sequence")
		}
		seen := map[byte]bool{}
		for _, v := range r.offers[:9] {
			if seen[v] || v < 1 || v > 32 {
				t.Fatal(r.offers)
			}
			seen[v] = true
		}
		// 56.7.15, week one. The second choice was the third card on floor 9.
		if i == 0 {
			r.offers = [12]byte{10, 14, 12, 16, 19, 4, 6, 32, 23}
		}
		if _, e = r.handle(39, make([]byte, 64), now); e == nil {
			t.Fatal("killed before loading")
		}
		for y := byte(0); y <= 16; y++ {
			if r.scene.Room.Y != y || r.scene.Room.ID != week.Dungeon.Rooms[y].ID {
				t.Fatal(y)
			}
			_, err = r.handle(37, make([]byte, 16), now)
			check(err)
			if y == 16 {
				break
			}
			step := make([]byte, 128)
			step[1] = y + 1
			now = now.Add(8 * time.Second)
			if y > 0 {
				if _, e = r.handle(45, step, now); e == nil {
					t.Fatal("skipped fight")
				}
				kill := make([]byte, 80)
				le.PutUint16(kill, 4096)
				out, err = r.handle(39, kill, now)
				check(err)
				if len(out) != 2 || out[1].ID != 38 || r.floors != y {
					t.Fatal("kill", y)
				}
				out, err = r.handle(39, kill, now)
				check(err)
				if len(out) != 1 || r.floors != y {
					t.Fatal("duplicate kill")
				}
			}
			if j := slices.Index(c.BuffFloors, int32(y)); j >= 0 {
				if _, e = r.handle(45, step, now); e == nil {
					t.Fatal("skipped cards")
				}
				if _, e = r.handle(gamewire.CloisterSelect, []byte{0, 99}, now); e == nil {
					t.Fatal("foreign card")
				}
				if _, e = r.handle(gamewire.CloisterSelect, []byte{64, r.offers[(j+1)%3*3], 0, 0, 0, 0, 0, 0}, now); e == nil || !r.waiting {
					t.Fatal("accepted a different floor's card")
				}
				pick := []byte{0, r.offers[j*3]}
				if i == 0 {
					pick = []byte{0x40, []byte{10, 4, 6}[j], 0, 0, 0, 0, 0, 0}
				}
				out, err = r.handle(gamewire.CloisterSelect, pick, now)
				check(err)
				if len(out) != 2 || len(out[0].Body) != 6 || out[0].Body[5] != pick[1] ||
					r.waiting || r.offers[9+j] != pick[1] || !r.due.Equal(now.Add(c.MoveDelay)) {
					t.Fatal("buff ack")
				}
				if _, e = r.handle(gamewire.CloisterSelect, []byte{0, r.offers[j*3+1]}, now); e == nil {
					t.Fatal("changed a confirmed card")
				}
			}
			now = now.Add(c.MoveDelay)
			out, leave, e := r.tick(now)
			check(e)
			if leave || len(out) != 1 || out[0].ID != 2404 {
				t.Fatal("missing door", y)
			}
			if y == 0 && i == 0 {
				now = now.Add(4 * time.Second)
				out, _, err = r.tick(now)
				check(err)
				if len(out) != 1 || out[0].ID != 29 {
					t.Fatal("starting room fallback")
				}
			} else {
				_, err = r.handle(45, step, now)
				check(err)
			}
		}
		report := make([]byte, 21)
		if i == 0 {
			report = make([]byte, 24)
		}
		le.PutUint16(report[1:], 500)
		le.PutUint32(report[3:], 20)
		le.PutUint32(report[7:], 10)
		out, err = r.handle(gamewire.CloisterReport, report, now)
		check(err)
		if !r.finished || len(out) != 3 || out[2].ID != 2403 || len(r.result) != 21 || le.Uint32(r.result[2:]) != 15 || le.Uint32(r.result[16:]) != 55 || r.scene.FatigueUsed != 156 {
			t.Fatal(r.result)
		}
		_, err = r.handle(gamewire.CloisterReport, report, now)
		check(err)
		p, _, e := store.FinishCloister(ctx, role.ID, r.key, c, r.started, 15, 1, 1000)
		check(e)
		if p.Weekly != 55 || p.Best != le.Uint32(r.result[12:]) {
			t.Fatal("duplicate settlement", p)
		}
		if i == 0 {
			bad := [7]uint32{999}
			if _, e := store.CloisterGrowth(ctx, role.ID, c, now, &bad); e == nil {
				t.Fatal("illegal allocation")
			}
			set := [7]uint32{25, 10}
			p, e = store.CloisterGrowth(ctx, role.ID, c, now, &set)
			check(e)
			if p.Available != 20 {
				t.Fatal(p)
			}
			for _, k := range []string{"second", "third", "fourth"} {
				p, _, e = store.FinishCloister(ctx, role.ID, k, c, r.started, 15, 50, 1000)
				check(e)
			}
			if p.Weekly != 160 || p.Available != 125 {
				t.Fatal(p)
			}
		} else if p.Spent[0] != 25 {
			t.Fatal("lost growth across weekly reset")
		}
		if _, leave, e := r.tick(now.Add(12 * time.Second)); e != nil || !leave {
			t.Fatal("result timeout")
		}
		_, err = normalReturnPackets(r.scene, s)
		check(err)
	}
	if s.Position != origin {
		t.Fatal("lost origin", s.Position)
	}
}
