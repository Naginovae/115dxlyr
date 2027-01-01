package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"encoding/hex"
	"os"
	"testing"
	"time"
)

func TestNightmareCombatObservation567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("actual current PVF")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportConquest(a)
	if e != nil {
		t.Fatal(e)
	}
	var d catalog.Dungeon
	var room catalog.Room
	for _, stage := range rules[32].Stages {
		for _, maze := range stage.Mazes {
			if maze.ID == 100004531 {
				for _, r := range maze.Rooms {
					if r.ID == 100014287 {
						d, room = maze, r
					}
				}
			}
		}
	}
	if len(room.Monsters) != 1 || room.Monsters[0].Template != 109018232 {
		t.Fatal("missing actual boss")
	}
	// Stage64 real C39: role1 actor4096, exact 104-byte captured plaintext.
	death, e := hex.DecodeString("0010000001000000000000000000000000000d7830cf01020000020000000111010100007830cf010200000200fc02e40000000000c32f0091000000378a8b6506000000fc02e400fc02e400000018001e000000000000000000ffffffff000081b2ac3f00000000")
	if e != nil || len(death) != 104 {
		t.Fatal("fixture", e)
	}
	role := characters.Role{ID: 1, Fame: 164446}
	scene := &tutorial.Session{Actor: 1, Role: 1, Dungeon: d, Room: room, Raid: true, Active: true}
	now := time.Unix(1798734268, 862475800)
	obs := nightmareCombatObservation567{}
	if got := obs.observe(now, scene, role, 39, death, true); got != nil {
		t.Fatal("before loaded", got)
	}
	if _, e = scene.Handle(37, make([]byte, 16)); e != nil {
		t.Fatal(e)
	}
	got := obs.observe(now, scene, role, 37, make([]byte, 16), false)
	if got == nil || got["kind"] != "nightmare_boss_room_loaded" {
		t.Fatal(got)
	}
	bs := got["bosses"].([]nightmareObservedBoss567)
	if len(bs) != 1 || bs[0].Actor != 4096 || bs[0].Template != 109018232 || bs[0].Level != 145 || bs[0].Rank != 3 {
		t.Fatal(bs)
	}
	if got = obs.observe(now.Add(time.Second), scene, role, 37, make([]byte, 16), false); got != nil {
		t.Fatal("duplicate load resets timing", got)
	}
	bad := append([]byte(nil), death...)
	bad[0], bad[1] = 1, 0
	if _, e = scene.Handle(39, bad); e == nil {
		t.Fatal("old actor collision accepted")
	}
	if scene.Dead[1] || scene.Dead[4096] {
		t.Fatal("bad death mutates scene")
	}
	if _, e = scene.Handle(39, death); e != nil {
		t.Fatal("actual death", e)
	}
	got = obs.observe(now.Add(1848*time.Millisecond), scene, role, 39, death, true)
	if got == nil || got["ms_since_room_loaded"] != int64(1848) || got["fame"] != role.Fame || got["c39_plain_bytes"] != 104 || got["c39_payload_hex"] != hex.EncodeToString(death) || got["boss"] != bs[0] {
		t.Fatal(got)
	}
	if !scene.Dead[4096] || !scene.RaidRoomCleared {
		t.Fatal("observer prevented real scene death")
	}
	if got = obs.observe(now.Add(2*time.Second), scene, role, 39, death, false); got != nil {
		t.Fatal("duplicate death", got)
	}
	var other characters.Role
	other.ID = 2
	other.Fame = 80000
	if got = obs.observe(now, scene, other, 37, make([]byte, 16), false); got != nil {
		t.Fatal("different role", got)
	}
}
