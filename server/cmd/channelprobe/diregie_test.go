package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func assertDiregieWaiting(t *testing.T, m *raidSession, s *soloRun, scene *tutorial.Session, out []gamewire.RaidPacket) {
	t.Helper()
	if scene != nil || !m.paidSolo(s) || !m.atCamp || m.location != 0 || !s.nextAt.IsZero() || m.roster.State != 2 {
		t.Fatal("expected a paid run waiting on the airship", s.stage)
	}
	for _, pkt := range out {
		if pkt.ID == 28 || pkt.ID == 29 || pkt.ID == 2781 && binary.LittleEndian.Uint32(pkt.Body[8:]) != 0 {
			t.Fatal("board sent an unsolicited map", pkt.ID)
		}
		if (pkt.ID == 2781 || pkt.ID == 2782) && binary.LittleEndian.Uint32(pkt.Body) != uint32(m.roster.Actor) {
			t.Fatal("returned the wrong actor to the airship", pkt.ID)
		}
	}
}

func selectDiregieForTest(t *testing.T, now time.Time, m *raidSession, s *soloRun, town *world.Session, id uint16, choice int) *tutorial.Session {
	t.Helper()
	_, targets := gamewire.DiregieStage(m.roster, s.stages[s.stage].ID, s.stage)
	if len(targets) <= choice {
		t.Fatal("no destination", s.stage)
	}
	target := targets[choice]
	p := make([]byte, 8)
	if id == 2366 {
		p = make([]byte, 16)
	}
	binary.LittleEndian.PutUint32(p[1:], target.Node)
	key, used := s.key, town.Role.FatigueUsed
	scene, out, err := m.diregieTravel(now, s, town, nil, id, p)
	if err != nil || scene == nil || scene.Dungeon.ID != target.Dungeon || m.location != target.Node || m.atCamp || len(scene.Room.Monsters) == 0 {
		t.Fatalf("entry at %+v failed: %v", target, err)
	}
	acks, maps := 0, 0
	for _, pkt := range out {
		if pkt.Kind == 1 && pkt.ID == id && len(pkt.Body) == 8 && pkt.Body[0] == 1 {
			acks++
		}
		if pkt.ID == 29 {
			maps++
			for _, actor := range scene.Room.Monsters {
				if actor.Rank == 3 && !bytes.Contains(pkt.Body, binary.LittleEndian.AppendUint32(nil, actor.Template)) {
					t.Fatalf("missing boss %d in N29 %x", actor.Template, pkt.Body)
				}
			}
		}
	}
	if acks != 1 || maps != 1 || key != s.key || used != town.Role.FatigueUsed {
		t.Fatal("entry changed admission or sent an invalid batch", acks, maps)
	}
	if _, _, err = m.diregieTravel(now, s, town, scene, id, p); err == nil {
		t.Fatal("duplicate move during loading")
	}
	return scene
}

func TestDiregieNightmareSharedHP(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	maps, err := catalog.ImportMichaelaStages(a)
	if err != nil {
		t.Fatal(err)
	}
	x, err := loadSoloCatalog(a, maps)
	if err != nil {
		t.Fatal(err)
	}
	course := x.modes[14]["heroes"]
	store, role := soloStore(t)
	town := &world.Session{Role: role, Store: store, Transient: true, Position: characters.Position{Town: 228, Area: 2}}
	for i, node := range []uint32{17, 93, 97} {
		now := time.Unix(1798704000+int64(i), 0)
		req := gamewire.RaidCreateRequest{Raid: 14, Title: []byte("ABC"), Options: [6]byte{0, 0, 0, 7, 4}}
		m := raidSession{started: now, rule: catalog.RaidRecruitment{Raid: 14}, course: course, atCamp: true, roster: gamewire.RaidRoster{Actor: uint16(role.ID), Key: gamewire.RaidKey(uint16(role.ID), 2, 73), Party: 1, State: 2, Request: req, Area: 2}}
		var s soloRun
		if _, err := s.pay(now, town, &role, 14, 0, nil, 0); err != nil {
			t.Fatal(err)
		}
		s.stages, err = m.diregiePlan()
		if err != nil {
			t.Fatal(err)
		}
		// 56.7.15 sends a team marker for node 97 independently of Enter.
		ping := make([]byte, 32)
		copy(ping, []byte{0xfe, 3, 0, 0, 0, 97, 0, 0, 0, 1, 0, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255})
		if _, _, e := m.diregieTravel(now, &s, town, nil, 2369, ping); e == nil || !m.atCamp || m.location != 0 {
			t.Fatal("team marker moved the party")
		}
		for _, bad := range []uint32{0, 5, 6, 7, 8, 77, 400002242, 100004601} {
			p := make([]byte, 8)
			binary.LittleEndian.PutUint32(p[1:], bad)
			if _, _, e := m.diregieTravel(now, &s, town, nil, 2367, p); e == nil || !m.atCamp || m.location != 0 {
				t.Fatal("invalid node accepted", bad)
			}
		}
		scene := selectDiregieForTest(t, now, &m, &s, town, 2367, i)
		if m.location != node || scene.Dungeon.ID != 100004601+uint32(i) || scene.Room.ID != 100015219+uint32(i) || scene.Room.Monsters[0].Template != 109018566+uint32(i) || course[0].ID != 100004601 {
			t.Fatal("incorrect first fight, or modified shared catalog", i, scene.Dungeon.ID, scene.Room.ID, scene.Room.Monsters[0].Template)
		}
	}
}
