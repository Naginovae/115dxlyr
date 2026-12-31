package catalog_test

import (
	"encoding/binary"
	"os"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

func TestJudgmentSceneEntry(t *testing.T) {
	path := os.Getenv("DNF_TEST_565_CACHE")
	if path == "" {
		t.Skip("requires the CN 56.5.15 judgment cache")
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	j, err := catalog.ImportMichaelaJudgment(a)
	if err != nil {
		t.Fatal(err)
	}
	b, err := j.NewInstance(nil)
	if err != nil {
		t.Fatal(err)
	}
	// A retreat may reinstall the same scene. Loading and clearing it must
	// leave the source projection intact for another player.
	visited := map[uint32]bool{}
	enter := func(d catalog.Dungeon, boss uint32) {
		t.Helper()
		s, e := tutorial.NewQuestDungeon(d, 2)
		if e != nil {
			t.Fatal(d.ID, e)
		}
		s.Role, s.Raid = 2, true
		packets, e := s.Start()
		if e != nil || len(packets) != 2 || packets[0].ID != 28 || packets[1].ID != 29 {
			t.Fatal(d.ID, "missing native entry", e)
		}
		if _, e = s.Handle(37, make([]byte, 16)); e != nil || !s.Loaded {
			t.Fatal(d.ID, "failed load", e)
		}
		visited[d.ID] = true
		if boss == 0 {
			return
		}
		if !d.NoExperience || !d.NoFatigue || [2]byte{s.Room.X, s.Room.Y} != d.Boss ||
			len(s.Room.Monsters) != 1 || s.Room.Monsters[0].Template != boss || s.Room.Monsters[0].Rank != 3 {
			t.Fatal(d.ID, "missing intended boss")
		}
		report := make([]byte, 64)
		binary.LittleEndian.PutUint16(report, 4096)
		binary.LittleEndian.PutUint16(report[4:], s.Actor)
		if _, e = s.Handle(39, report); e != nil || !s.RaidRoomCleared || !s.Dead[4096] {
			t.Fatal(d.ID, "boss could not be cleared", e)
		}
	}
	// 142 and 143 are listed by the phase but have no directly selectable
	// board slots. Check these and the home/field scenes in their native form.
	for _, id := range []uint32{j.Home, j.Field, 100005142, 100005143} {
		enter(j.Dungeons[id], 0)
	}
	fight := func(i *catalog.MichaelaJudgmentInstance, p catalog.MichaelaJudgmentPlacement) *catalog.MichaelaJudgmentInstance {
		t.Helper()
		d, ok := i.Target(p.Location)
		if !ok || d.ID != p.Dungeon || len(d.Rooms) != len(j.Dungeons[d.ID].Rooms) {
			t.Fatal("invalid native target", p)
		}
		enter(d, p.Boss)
		next, e := i.Clear(p.Location, d.ID)
		if e != nil {
			t.Fatal(d.ID, e)
		}
		return next
	}
	for _, p := range b.Nodes {
		if p.Ring >= 0 {
			b = fight(b, p)
		}
	}
	b = fight(b, b.Nodes[len(b.Nodes)-1])
	if j.Dungeons[100005145].NoExperience {
		t.Fatal("overwrote source experience rule")
	}
	after, err := b.Advance(195 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, board := range []*catalog.MichaelaJudgmentInstance{b, after} {
		for n := 0; n < 3; n++ {
			board = fight(board, board.Nodes[0])
		}
		if !board.CanSettle() {
			t.Fatal("unsettled board")
		}
	}
	if len(visited) != len(j.Dungeons) {
		t.Fatal("untested dungeon", visited)
	}
	t.Logf("%d native dungeons loaded, all %d object bosses confirmed", len(visited), len(j.Objects))
}
