package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPartyPortalGate567Actual(t *testing.T) {
	cache, dir := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if cache == "" || dir == "" {
		t.Skip("requires current PVF and world")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	wc, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	table, e := world.LoadChannelTownTable(a, &wc)
	if e != nil {
		t.Fatal(e)
	}
	courses, e := loadConquests(a)
	if e != nil {
		t.Fatal(e)
	}
	wr, wb, e := catalog.ImportWorldBossRoute(a)
	if e != nil {
		t.Fatal(e)
	}
	courses[113] = &conquestCourse{rule: wr, worldBoss: wb}
	if resource := os.Getenv("DNF_TEST_EMBER_DIR"); resource != "" {
		r, e := catalog.ImportEmber567(a, resource)
		if e != nil {
			t.Fatal(e)
		}
		courses[130] = emberCourse567(r)
	}
	if resource := os.Getenv("DNF_TEST_DREAM_DIR"); resource != "" {
		r, e := catalog.ImportDreamTower567(a, resource)
		if e != nil {
			t.Fatal(e)
		}
		courses[100] = dreamCourse567(r)
	}

	legions, e := catalog.ImportLegionSolo(a)
	if e != nil {
		t.Fatal(e)
	}
	_, channels, e := withLocalRaids(localRaidSeed(t), table, &wc, &qc, courses)
	if e != nil {
		t.Fatal(e)
	}
	store, role := soloStore(t)
	role.Level = 115
	role.Fame = 999999
	if e = store.OpenQuests(t.Context()); e != nil {
		t.Fatal(e)
	}
	quest := func(id uint16) {
		if id == 0 {
			return
		}
		if e := store.AcceptQuest(t.Context(), role.ID, id, wc.Source.Checksum, 0); e != nil {
			t.Fatal(e)
		}
		if _, e := store.FinishQuest(t.Context(), role.ID, id, wc.Source.Checksum, catalog.QuestReward{}, func(uint64) byte { return 115 }); e != nil {
			t.Fatal(e)
		}
	}
	done := map[uint16]bool{}
	finish := func(id uint16) {
		if !done[id] {
			quest(id)
			done[id] = true
		}
	}
	check := func(t *testing.T, typ uint32, course *conquestCourse, raidRule catalog.RaidRecruitment, legionContent uint16, recruit, wait catalog.ConquestArea) {
		t.Helper()
		if recruit.Town == wait.Town && recruit.Area == wait.Area {
			return
		}
		if !channels.enabled(typ) {
			t.Logf("skip inactive channel %d", typ)
			return
		}
		if course != nil {
			finish(uint16(course.rule.RequiredQuest))
		}
		dst := wc.Areas[catalog.AreaKey(wait.Town, wait.Area)]
		q, e := dst.EntryQuest(wc.Source.Format)
		if e != nil {
			t.Fatal(e)
		}
		finish(q)
		if len(dst.Walkable) == 0 {
			t.Fatal("missing wait", typ, wait)
		}
		point := dst.Walkable[0]
		town := &world.Session{Store: store, Role: role, Transient: true, Catalog: &wc, Position: characters.Position{Town: recruit.Town, Area: recruit.Area, X: recruit.X, Y: recruit.Y}}
		c := channel.Config{Type: typ, ServerID: 2, ChannelID: 55}
		s, r, l := conquestSession{}, raidSession{rule: raidRule}, legionSession{}
		body := make([]byte, 32)
		binary.LittleEndian.PutUint32(body, wait.Town)
		binary.LittleEndian.PutUint32(body[4:], wait.Area)
		binary.LittleEndian.PutUint16(body[8:], uint16(max(0, point[0])))
		binary.LittleEndian.PutUint16(body[10:], uint16(max(0, point[1])))
		body[12] = 5
		binary.LittleEndian.PutUint32(body[13:], recruit.Town)
		binary.LittleEndian.PutUint16(body[17:], uint16(recruit.Area))
		if typ == 113 {
			if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE60_CAPTURE"); cap != "" {
				paths, e := filepath.Glob(filepath.Join(cap, "*request-619-id-36.bin.decrypted"))
				if e != nil || len(paths) != 1 {
					t.Fatal(paths, e)
				}
				body, e = os.ReadFile(paths[0])
				if e != nil {
					t.Fatal(e)
				}
			}
		}
		req, e := gamewire.DecodeAreaChange(body)
		if e != nil {
			t.Fatal(e)
		}
		goGate := func() uint16 {
			return partyPortalGate567(c, channels, course, &s, &r, &l, legions, &role, town, req, body)
		}
		orig := town.Position
		code := goGate()
		src := wc.Areas[catalog.AreaKey(recruit.Town, recruit.Area)]
		hasPortal := false
		for _, p := range src.Portals {
			if p.Town == wait.Town && p.Area == wait.Area {
				hasPortal = true
			}
		}
		if !hasPortal {
			// Forest hard preparation area3 is entered by native C12
			// after selecting hard on the common entrance UI. Never
			// create a new direct physical door the actual map lacks.
			if typ != 96 || legionContent != 105 || code != 4 {
				t.Fatal("unknown missing portal", typ, legionContent, code)
			}
			t.Log("hard Forest area3 no physical door; mode selected through shared normal entrance")
			return
		}
		if code != 19 {
			t.Fatalf("native prompt %d: %d source=%+v dest=%+v", typ, code, orig, req)
		}
		if town.Position != orig || s.key != 0 || r.roster.Key != 0 || l.key != 0 {
			t.Fatal("prompt moved or created team", typ)
		}
		ack := gamewire.AreaFailure(code, req.Town, req.Area)
		if len(ack) != 11 || ack[0] != 0 || binary.LittleEndian.Uint16(ack[1:]) != 19 || binary.LittleEndian.Uint32(ack[3:]) != wait.Town || binary.LittleEndian.Uint32(ack[7:]) != wait.Area {
			t.Fatal(ack)
		}
		if goGate() != 19 {
			t.Fatal("repeat must prompt", typ)
		}
		key := gamewire.RaidKey(uint16(role.ID), 2, 55)
		if course != nil {
			s = conquestSession{key: key, owner: role.ID, course: course, phase: conquestParty}
		} else if raidRule.Raid != 0 {
			r.roster = gamewire.RaidRoster{Key: key, Actor: uint16(role.ID), Request: gamewire.RaidCreateRequest{Raid: raidRule.Raid}}
		} else {
			l = legionSession{key: key, content: legionContent}
		}
		if goGate() != 0 {
			t.Fatal("owned gate blocked", typ)
		}
		if _, e = town.Handle(36, body); e != nil || town.Position.Area != wait.Area {
			t.Fatal("owned movement", typ, e, town.Position)
		}
		if goGate() != 0 {
			t.Fatal("same room should not prompt", typ)
		}
		town.Position = orig
		if course != nil {
			s.owner++
		} else if raidRule.Raid != 0 {
			r.roster.Actor++
		} else {
			l.content = 65535
		}
		if goGate() != 4 {
			t.Fatal("foreign team not rejected", typ)
		}
		s = conquestSession{}
		r.roster = gamewire.RaidRoster{}
		l = legionSession{}
		if goGate() != 19 {
			t.Fatal("leave should prompt again", typ)
		}
		req.PreviousArea = uint16(recruit.Area + 9)
		if goGate() != 4 {
			t.Fatal("stale source not rejected", typ)
		}
		req.PreviousArea = uint16(recruit.Area)
		role.Level = 1
		if goGate() != 4 {
			t.Fatal("low level opened prompt", typ)
		}
		role.Level = 115
		t.Logf("verified channel%d %d/%d->%d/%d", typ, recruit.Town, recruit.Area, wait.Town, wait.Area)
	}
	for typ, course := range courses {
		t.Run(fmt.Sprint(typ), func(t *testing.T) {
			check(t, typ, course, catalog.RaidRecruitment{}, 0, course.rule.Recruiting, course.rule.Waiting)
		})
	}
	for _, route := range localRaidRoutes {
		if route.raid != 0 {
			rr, e := route.recruitment(a)
			if e != nil {
				t.Fatal(e)
			}
			t.Run(fmt.Sprint(route.typ), func(t *testing.T) {
				check(t, route.typ, nil, rr, 0, catalog.ConquestArea{Town: route.town, Area: 1}, catalog.ConquestArea{Town: route.town, Area: 2})
			})
		} else {
			for _, l := range legions {
				if l.Town == route.town {
					t.Run(fmt.Sprint(route.typ, "_", l.Content), func(t *testing.T) {
						check(t, route.typ, nil, catalog.RaidRecruitment{}, l.Content, catalog.ConquestArea{Town: l.Town, Area: l.CampArea}, catalog.ConquestArea{Town: l.Town, Area: l.Area})
					})
				}
			}
		}
	}
}
