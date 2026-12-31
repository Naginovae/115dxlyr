package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

// Drive the same scene handlers as a CN solo connection. Use only the actor
// IDs advertised by N29 or N2194, including multi-boss rooms.
func checkSoloCombatMap(t *testing.T, d catalog.Dungeon) {
	t.Helper()
	const actor uint16 = 214
	scene, err := tutorial.NewQuestDungeon(d, actor)
	if err != nil {
		t.Fatal(err)
	}
	scene.Raid, scene.Role = true, int64(actor)
	scene.Gameplay = &catalog.Gameplay{}
	start, err := scene.Start()
	if err != nil || !scene.Active || scene.Loaded || scene.RaidRoomCleared {
		t.Fatalf("start dungeon %d: %v", d.ID, err)
	}
	if len(start) != 2 || start[0].ID != 28 || start[1].ID != 29 ||
		len(start[0].Body) < 4 || binary.LittleEndian.Uint32(start[0].Body) != d.ID {
		t.Fatalf("unexpected dungeon header %d", d.ID)
	}
	b := start[1].Body
	room := scene.Room
	if room.DynamicBoss != 0 {
		checkVenusSpawn(t, scene, b)
		return
	}
	if len(b) < 37 || b[0] != room.X || b[1] != room.Y || binary.LittleEndian.Uint32(b[32:]) != room.ID ||
		int(b[36]) != len(room.Monsters) || len(b) != 37+22*len(room.Monsters)+4 {
		t.Fatalf("invalid map header or actor count %d", room.ID)
	}
	var bosses []uint16
	for i, m := range room.Monsters {
		row := b[37+i*22:]
		entity := binary.LittleEndian.Uint16(row[6:])
		if entity != uint16(4096+i) || m.Row != uint32(i) || binary.LittleEndian.Uint32(row[8:]) != m.Template ||
			row[12] != m.Level || row[13] != m.Rank {
			t.Fatalf("invalid spawn row %d map %d", i, room.ID)
		}
		if m.Rank == 3 {
			if m.Team != 100 {
				t.Fatalf("non-hostile boss %d", m.Template)
			}
			bosses = append(bosses, entity)
		}
	}
	if len(bosses) == 0 {
		t.Fatalf("no clearable boss in map %d", room.ID)
	}
	if _, err = scene.Handle(37, make([]byte, 16)); err != nil || !scene.Loaded || scene.RaidRoomCleared {
		t.Fatalf("load map %d: %v", room.ID, err)
	}
	for i, entity := range bosses {
		death := make([]byte, 64)
		binary.LittleEndian.PutUint32(death, uint32(entity))
		binary.LittleEndian.PutUint16(death[4:], actor)
		want := i+1 == len(bosses)
		p, err := scene.Handle(39, death)
		if err != nil || len(p) != 2 || !scene.Dead[entity] || scene.RaidRoomCleared != want ||
			scene.Completed || len(scene.Drops) != 0 {
			t.Fatalf("map %d boss %d/%d: clear=%v ordinary=%v err=%v", room.ID, i+1, len(bosses), scene.RaidRoomCleared, scene.Completed, err)
		}
		if replay, err := scene.Handle(39, death); err != nil || len(replay) != 1 || replay[0].ID != 39 ||
			scene.RaidRoomCleared != want || len(scene.Dead) != i+1 {
			t.Fatalf("duplicate death changed progression in map %d: %v", room.ID, err)
		}
	}
	if _, err = scene.Settlement(46, make([]byte, 16)); err == nil {
		t.Fatalf("ordinary settlement in raid map %d", room.ID)
	}
}

func TestSoloMapsCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to the CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	michaela, err := catalog.ImportMichaelaStages(a)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := loadSoloCatalog(a, michaela)
	if err != nil {
		t.Error(err)
	}
	check := func(group string, stages []catalog.Dungeon) {
		if len(stages) == 0 {
			t.Errorf("no stages for %s", group)
		}
		for i, d := range stages {
			t.Run(fmt.Sprintf("%s/%02d-%d", group, i+1, d.ID), func(t *testing.T) {
				checkSoloCombatMap(t, d)
			})
		}
	}
	var raids, legions int
	for _, id := range []byte{2, 3, 6, 7, 8, 11, 12, 13, 14, 15} {
		route := snapshot.raids[id]
		if len(snapshot.pools[id]["normal"]) == 0 {
			t.Errorf("no payout table for raid %d", id)
		}
		if id == 15 {
			if len(route) != 11+19 {
				t.Errorf("incomplete Michaela route: %d", len(route))
			}
			for i := 0; i < min(11, len(route)); i++ {
				if route[i].ID != 100005126+uint32(i) {
					t.Errorf("unexpected Michaela opening %d: %d", i, route[i].ID)
				}
			}
		}
		for mode, stages := range snapshot.modes[id] {
			check(fmt.Sprintf("raid-%d-%s", id, mode), stages)
			raids += len(stages)
		}
	}
	for id := uint16(101); id <= 107; id++ {
		l := snapshot.legions[id]
		check(fmt.Sprintf("legion-%d", id), l.Maps)
		legions += len(l.Maps)
	}
	t.Logf("checked %d raid and %d legion combat scenes", raids, legions)
}

func checkVenusSpawn(t *testing.T, scene *tutorial.Session, start []byte) {
	t.Helper()
	u32 := binary.LittleEndian.Uint32
	if scene.Dungeon.ID != 100003921 || scene.Room.ID != 100011986 || scene.Room.DynamicBoss != 109016982 ||
		len(start) != 41 || start[36] != 0 || start[0] != 1 || start[1] != 0 || u32(start[32:]) != 100011986 {
		t.Fatalf("bad event room %d", scene.Room.ID)
	}
	load := make([]byte, 16)
	p, err := scene.Handle(37, load)
	if err != nil || len(p) != 3 || p[0].ID != 37 || p[0].Kind != 1 || p[1].ID != 30 || p[2].Kind != 0 || p[2].ID != 2194 ||
		len(p[2].Body) != 100 || p[2].Body[0] != 3 {
		t.Fatal("bad dynamic load", err)
	}
	for i := 0; i < 3; i++ {
		row := p[2].Body[1+33*i:]
		if row[0] != 255 || row[1] != 255 || u32(row[2:]) != uint32(4096+i) || u32(row[6:]) != uint32(109016980+i) ||
			row[10] != 1 || row[11] != 3 || row[12] != 0 || u32(row[13:]) != 100 || u32(row[17:]) != 0xffffffff ||
			u32(row[21:]) != 0xffffffff || u32(row[25:]) != 0xffffffff || u32(row[29:]) != 0 {
			t.Fatalf("bad N2194 row %d", i)
		}
		death := make([]byte, 88)
		binary.LittleEndian.PutUint32(death, u32(row[2:]))
		binary.LittleEndian.PutUint16(death[4:], scene.Actor)
		if _, err = scene.Handle(39, death); err != nil || scene.RaidRoomCleared != (i == 2) {
			t.Fatalf("dynamic kill %d: %v", i, err)
		}
		if again, e := scene.Handle(39, death); e != nil || len(again) != 1 || scene.RaidRoomCleared != (i == 2) {
			t.Fatal("duplicate death", i, e)
		}
		if replay, e := scene.Handle(37, load); e != nil || len(replay) != 2 || replay[1].ID != 30 {
			t.Fatal("spawned twice", i, e)
		}
	}
	if _, err := scene.Settlement(46, make([]byte, 16)); err == nil {
		t.Fatal("ordinary settlement in dynamic map")
	}
}
