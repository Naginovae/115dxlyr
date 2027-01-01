package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
	"os"
	"path/filepath"
	"testing"
)

func TestSpecialWaitingPartyVitals567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("actual source")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	legions, e := catalog.ImportLegionSolo(a)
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
	role := characters.Role{ID: 1, Level: 115}
	key := gamewire.RaidKey(1, 2, 3)
	total := 0
	check := func(typ uint32, pos characters.Position, course *conquestCourse, conq *conquestSession, raid *raidSession, legion *legionSession) {
		t.Helper()
		total++
		c := channel.Config{Type: typ, ServerID: 2, ChannelID: 3}
		routes := localRaidChannels{types: []uint32{typ}}
		town := &world.Session{Role: role, Position: pos, Transient: true}
		get := func(scene *tutorial.Session, gate bool) uint16 {
			return specialWaitingPartyActor567(c, routes, course, conq, raid, legion, legions, &role, town, scene, gate)
		}
		if get(nil, false) != 1 {
			t.Fatalf("waiting type %d pos %+v not projected", typ, pos)
		}
		if get(&tutorial.Session{Active: true}, false) != 0 || get(nil, true) != 0 {
			t.Fatal("combat or loading projected")
		}
		town.Transient = false
		if get(nil, false) != 0 {
			t.Fatal("ordinary town projected")
		}
		town.Transient = true
		town.Role.ID = 2
		if get(nil, false) != 0 {
			t.Fatal("foreign role projected")
		}
		town.Role = role
		town.Position.Area = 0
		if pos.Area != 0 && get(nil, false) != 0 {
			t.Fatal("recruit hall projected")
		}
		town.Position = pos
		c.ChannelID = 4
		if get(nil, false) != 0 {
			t.Fatal("different channel projected")
		}
	}
	for _, route := range localRaidRoutes {
		if route.raid != 0 {
			r := raidSession{rule: catalog.RaidRecruitment{Raid: route.raid}, roster: gamewire.RaidRoster{Actor: 1, Key: key, Request: gamewire.RaidCreateRequest{Raid: route.raid}}}
			check(route.typ, characters.Position{Town: route.town, Area: 2}, nil, nil, &r, nil)
			continue
		}
		for _, rule := range legions {
			if rule.Town == route.town {
				l := legionSession{key: key, content: rule.Content}
				check(route.typ, characters.Position{Town: rule.Town, Area: rule.Area}, nil, nil, nil, &l)
			}
		}
	}
	for typ, course := range courses {
		if course.rule.Waiting.Town == 0 {
			continue
		}
		s := conquestSession{course: course, key: key, owner: 1, phase: conquestParty}
		check(typ, characters.Position{Town: course.rule.Waiting.Town, Area: course.rule.Waiting.Area}, course, &s, nil, nil)
	}
	if total < 24 {
		t.Fatalf("incomplete route coverage %d", total)
	}
	t.Logf("%d authored waiting route variants scoped", total)
}

func TestSpecialWaitingPeerActualStage69(t *testing.T) {
	d := os.Getenv("DNF_TEST_WAITING_STAGE69_CAPTURE")
	if d == "" {
		t.Skip("stage69 capture")
	}
	prefix := "game-1798739521587711400-send-"
	read := func(name string) []byte {
		b, e := os.ReadFile(filepath.Join(d, prefix+name))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	roster := read("000119-kind-0-id-9.bin")
	place := read("000122-kind-0-id-24.bin")
	actor := read("000128-kind-0-id-2.bin")
	if len(roster) != 148 || len(place) != 19 || len(actor) != 1539 || actor[0] != 0 {
		t.Fatal("unexpected real capture")
	}
	ps := []gamewire.RaidPacket{{ID: 9, Body: roster}, {ID: 24, Body: place}}
	projected := withSpecialWaitingPeer567(ps, 1)
	peer, e := gamewire.TownPartySelfPeer567(1, 100)
	if e != nil || len(projected) != 3 || projected[2].ID != 11 || !bytes.Equal(projected[2].Body, peer.Body) || !bytes.Equal(projected[0].Body, roster) || !bytes.Equal(projected[1].Body, place) {
		t.Fatal("actual roster/placement peer order")
	}
	withExisting := withSpecialWaitingPeer567(append([]gamewire.RaidPacket{peer}, ps...), 1)
	if len(withExisting) != 3 || withExisting[2].ID != 11 {
		t.Fatal("duplicate peer")
	}
	if len(withSpecialWaitingPeer567(ps, 0)) != 2 {
		t.Fatal("combat peer")
	}
	if len(withSpecialWaitingPeer567([]gamewire.RaidPacket{{ID: 9, Body: make([]byte, 12)}}, 1)) != 1 {
		t.Fatal("disband peer")
	}
	// Reconstruct common actor prefix used immediately before ActorBasic567, as
	// verified against native stage58; only shared town HUD value may change.
	common := append(append([]byte(nil), actor[:183]...), actor[187:]...)
	at, e := gamewire.ActorEmblemOffset567(common)
	if e != nil {
		t.Fatal(e)
	}
	at -= 41
	if common[at] != 0 {
		t.Fatal("stage69 empty town percentage not reproduced")
	}
	fixed, e := gamewire.WithTownPartyVitals567(common, 1, 100)
	if e != nil {
		t.Fatal(e)
	}
	wire, e := gamewire.ActorBasic567(fixed)
	if e != nil || wire[at+4] != 100 || !bytes.Equal(wire[:at+4], actor[:at+4]) || !bytes.Equal(wire[at+5:], actor[at+5:]) {
		t.Fatal("unrelated native actor fields changed", e)
	}
	t.Logf("actual C12 N9, N24, then N11=100; captured N2 percent at %d initially zero", at+4)
}
