package main

import (
	"encoding/binary"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

func TestPrimevalRoadBattleReplay(t *testing.T) {
	path, dir := os.Getenv("DNF_TEST_565_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if path == "" || dir == "" {
		t.Skip("requires 56.5 event export and installed base data")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), qc.Source.Checksum)
	check(err)
	a, err := pvf.OpenInspectionCache(path)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	road, err := loadRoadBattle(a, &g)
	check(err)
	if len(road.Dungeon.Mazes) != 6 {
		t.Fatalf("mazes: %d", len(road.Dungeon.Mazes))
	}
	for _, d := range road.Dungeon.Mazes {
		t.Run(fmt.Sprint(d.MazeIndex), func(t *testing.T) {
			ref, town := navigationSession(t)
			checkOrderError(t, ref.Store.EnableRoadSearch(road))
			s, err := tutorial.NewQuestDungeon(d, ref.Actor)
			checkOrderError(t, err)
			s.Role, s.Store, s.Run, s.Gameplay, s.FatigueLimit = ref.Role, ref.Store, "primeval-test", &g, 156
			checkOrderError(t, s.PreparePrimevalRoad(road, town.Role.Name, true))
			sel := make([]byte, 32)
			binary.LittleEndian.PutUint32(sel, d.ID)
			sel[9], sel[10] = 255, 255
			orderReplies(t, s, 16, sel, 16, 36, 28, 29)
			if s.FatigueUsed != 8 {
				t.Fatal(s.FatigueUsed)
			}
			if _, err := s.Handle(16, sel); err == nil {
				t.Fatal("duplicate start")
			}
			orderReplies(t, s, 37, make([]byte, 16), 37, 3, 30)
			if _, err := s.Handle(46, make([]byte, 64)); err == nil {
				t.Fatal("premature reward")
			}
			var boss uint32
			dead := make([]byte, 64)
			binary.LittleEndian.PutUint16(dead[4:], ref.Actor)
			for _, m := range s.Room.Monsters {
				if m.Template == s.Order.Boss {
					boss = m.Row + 4096
					continue
				}
				binary.LittleEndian.PutUint32(dead, m.Row+4096)
				orderReplies(t, s, 39, dead, 39, 38)
			}
			if s.Completed || boss == 0 || len(s.Drops) > 0 {
				t.Fatal("incorrect objective")
			}
			proof := make([]byte, 56)
			binary.LittleEndian.PutUint16(proof, ref.Actor)
			binary.LittleEndian.PutUint16(proof[2:], uint16(boss))
			if _, err := s.Handle(117, proof); err == nil {
				t.Fatal("boss check before crack death")
			}
			binary.LittleEndian.PutUint32(dead, boss)
			orderReplies(t, s, 39, dead, 39, 38, 31)
			if !s.Completed || len(s.Drops) == 0 {
				t.Fatal("missing primeval drops")
			}
			orderReplies(t, s, 39, dead, 39)
			orderReplies(t, s, 117, proof, 115)
			orderReplies(t, s, 117, proof, 115)
			binary.LittleEndian.PutUint16(proof[2:], 4096)
			if _, err := s.Handle(117, proof); err == nil {
				t.Fatal("boss check accepted an ordinary monster")
			}
			shard := false
			for obj, drop := range s.Drops {
				if drop.Template == catalog.RoadQuestItem {
					shard = true
				}
				pickup := make([]byte, 24)
				binary.LittleEndian.PutUint32(pickup, obj)
				orderReplies(t, s, 43, pickup, 39, 43, 14)
				orderReplies(t, s, 43, pickup, 39, 43)
			}
			if shard != (d.MazeIndex < 3) {
				t.Fatal("quest material from wrong target")
			}
			status, err := s.Store.RoadSearchStatus(t.Context(), s.Role, time.Now())
			checkOrderError(t, err)
			if !strings.Contains(status, "累计1/600") ||
				strings.Contains(status, "依卡1/36") != (d.MazeIndex%3 == 1) ||
				strings.Contains(status, "血之兽1/36") != (d.MazeIndex%3 == 2) ||
				d.MazeIndex >= 3 && strings.Contains(status, "太初装备0/54") {
				t.Fatalf("road search progress on maze %d: %s", d.MazeIndex, status)
			}
			for range 2 {
				orderReplies(t, s, 46, make([]byte, 64), 34, 35, 37, 1363, 364)
			}
			town.Position.Town, town.Position.Area = 269, 1
			tr, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, 2, 1})
			checkOrderError(t, err)
			if !tr.town || s.Active {
				t.Fatal("did not leave event")
			}
			used, _, err := s.Store.FatigueState(t.Context(), s.Role)
			checkOrderError(t, err)
			if used != 8 {
				t.Fatalf("fatigue %d", used)
			}
		})
		if d.MazeIndex >= 3 {
			for i, sequence := range []string{"object-first", "crack-first", "crack-only", "object-early"} {
				// Exercise each of the twelve original side rooms across the three
				// origin layouts, including both numbered rows of warp destinations.
				index := 4*(d.MazeIndex-3) + byte(i)
				t.Run(fmt.Sprintf("origin-%d/%s", index, sequence), func(t *testing.T) {
					replayOriginTrip(t, &g, road, d, index, sequence)
				})
			}
		}
	}
}

func replayOriginTrip(t *testing.T, g *catalog.Gameplay, road *catalog.PrimevalRoad, d catalog.Dungeon, index byte, sequence string) {
	ref, town := navigationSession(t)
	s, err := tutorial.NewQuestDungeon(d, ref.Actor)
	checkOrderError(t, err)
	s.Role, s.Store, s.Run, s.Gameplay, s.FatigueLimit = ref.Role, ref.Store, "origin-replay", g, 156
	checkOrderError(t, s.PreparePrimevalRoad(road, town.Role.Name, true))
	clears := 0
	s.OnClear = func(id uint32) error {
		if id != d.ClearMap {
			t.Fatalf("clear in side room %d", id)
		}
		clears++
		return nil
	}
	sel := make([]byte, 32)
	binary.LittleEndian.PutUint32(sel, d.ID)
	sel[9], sel[10] = 255, 255
	orderReplies(t, s, 16, sel, 16, 36, 28, 29)
	load := func() { orderReplies(t, s, 37, make([]byte, 16), 37, 3, 30) }
	load()
	move := func(x, y byte) []byte {
		b := make([]byte, 128)
		b[0], b[1] = x, y
		return b
	}
	branch, other := move(index%6, 1+index/6), move((index+1)%6, 1+index/6)
	refuse := func(id uint16, request []byte) {
		t.Helper()
		before := s.Room.ID
		if _, err := s.Handle(id, request); err == nil || s.Room.ID != before {
			t.Fatalf("accepted C%d in map %d", id, before)
		}
	}
	death := func(row uint32) []byte {
		b := make([]byte, 64)
		binary.LittleEndian.PutUint16(b, uint16(4096+row))
		binary.LittleEndian.PutUint16(b[4:], s.Actor)
		return b
	}
	var crack, object []byte
	for _, m := range s.Room.Monsters {
		switch m.Template {
		case 407005658:
			crack = death(m.Row)
		case 407005740:
			object = death(m.Row)
		default:
			refuse(45, branch)
			orderReplies(t, s, 39, death(m.Row), 39, 38)
		}
	}
	if crack == nil || object == nil {
		t.Fatal("missing origin actors")
	}
	if sequence == "object-early" {
		orderReplies(t, s, 39, object, 39, 38)
		if len(s.Drops) != 0 {
			t.Fatal("drop before origin trip")
		}
	}
	orderReplies(t, s, 45, branch, 45, 29)
	if s.Room.ID != 400007774+uint32(index) {
		t.Fatalf("unexpected origin room %d", s.Room.ID)
	}
	load()
	refuse(45, other)
	refuse(39, crack)
	refuse(39, object)
	if sequence != "crack-only" {
		orderReplies(t, s, 39, death(0), 39, 38)
	}
	if len(s.Drops) != 0 || s.Completed {
		t.Fatal("side room granted rewards")
	}
	back := orderReplies(t, s, 45, move(0, 0), 45, 29)
	expected := byte(2)
	if sequence == "object-early" {
		expected = 1
	}
	if s.Room.ID != d.ClearMap || back[1].Body[36] != expected {
		t.Fatal("wrong room or first wave restored")
	}
	load()
	refuse(45, branch)
	refuse(45, other)
	first, later := crack, object
	firstReplies, laterReplies := []uint16{39, 38, 31}, []uint16{39, 38}
	if sequence == "object-first" {
		first, later = object, crack
		firstReplies, laterReplies = laterReplies, firstReplies
	}
	p := orderReplies(t, s, 39, first, firstReplies...)
	count := len(s.Drops)
	if count == 0 || count != len(s.Order.Rewards) || int(binary.LittleEndian.Uint16(p[1].Body[2:])) != count {
		t.Fatalf("wrong reward count %d", count)
	}
	if sequence == "object-first" {
		if s.Completed || clears != 0 {
			t.Fatal("drop actor cleared the dungeon")
		}
		refuse(46, make([]byte, 64))
	}
	orderReplies(t, s, 39, first, 39)
	before := s.NextDrop
	// Test all three delivery paths with either actor arriving first:
	// immediate pickup, recovery between reports, and recovery on exit.
	wantMail := map[uint32]uint32{}
	if d.MazeIndex == 4 {
		navigationIDs(t, recoverOrderPackets(s), 488)
	}
	for key, drop := range s.Drops {
		if drop.Map != d.ClearMap || drop.Template == catalog.RoadQuestItem {
			t.Fatalf("unexpected origin drop %+v", drop)
		}
		request := make([]byte, 24)
		binary.LittleEndian.PutUint32(request, key)
		if d.MazeIndex == 3 {
			orderReplies(t, s, 43, request, 39, 43, 14)
		} else {
			wantMail[drop.Template] += drop.Count
			if d.MazeIndex == 4 {
				if refusal := orderReplies(t, s, 43, request, 43); refusal[0].Body[0] != 0 {
					t.Fatal("mailed drop could still be picked up")
				}
			}
		}
	}
	if sequence != "crack-only" {
		if sequence != "object-early" {
			p = orderReplies(t, s, 39, later, laterReplies...)
			if binary.LittleEndian.Uint16(p[1].Body[2:]) != 0 {
				t.Fatal("second payout")
			}
		}
		orderReplies(t, s, 39, later, 39)
	}
	if !s.Completed || clears != 1 || s.NextDrop != before || len(s.Drops) != count {
		t.Fatalf("settlement completed=%t clears=%d drops=%d", s.Completed, clears, len(s.Drops))
	}
	for _, drop := range s.Drops {
		if drop.Collected != (d.MazeIndex == 3) {
			t.Fatal("pickup status changed")
		}
	}
	orderReplies(t, s, 46, make([]byte, 64), 34, 35, 37, 1363, 364)
	refuse(45, other)
	if _, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "origin", 45, branch); err == nil || !s.Active {
		t.Fatal("late branch warp retried the dungeon")
	}
	tr, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "origin", 72, []byte{1, 2, 1})
	checkOrderError(t, err)
	if !tr.town || s.Active {
		t.Fatal("could not exit origin run")
	}
	used, _, err := s.Store.FatigueState(t.Context(), s.Role)
	checkOrderError(t, err)
	if used != 8 {
		t.Fatalf("charged %d fatigue for one trip", used)
	}
	if extra := recoverOrderPackets(s); len(extra) != 0 {
		t.Fatal("duplicate recovery")
	}
	letters, err := s.Store.Mails(t.Context(), s.Role)
	checkOrderError(t, err)
	gotMail := map[uint32]uint32{}
	for _, mail := range letters {
		for _, item := range mail.Assets.Items {
			gotMail[item.Template] += item.Count
		}
	}
	if !maps.Equal(gotMail, wantMail) {
		t.Fatalf("mailed rewards %v, want %v", gotMail, wantMail)
	}
}
