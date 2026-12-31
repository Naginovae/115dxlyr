package quest

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestLegionQuestObjectiveGuards(t *testing.T) {
	d := catalog.QuestDefinition{Kind: "[legion content clear]", Grade: "[side]",
		Script: catalog.Script{Cells: []pvf.Token{gateText("[fame value]"), gateNum(1)}}, ObjectiveCells: []pvf.Token{gateNum(3), gateNum(4), gateNum(1)}}
	goal, ok := legionGoal(d)
	if !ok || goal.first != 104 || goal.last != 105 || goal.required != 1 {
		t.Fatal("forest guide", goal)
	}
	d.ObjectiveCells[1] = gateNum(5)
	if ObjectiveSupported(d) {
		t.Fatal("accepted unknown content range")
	}
	d.Kind = "[legion operation clear]"
	d.ObjectiveCells = []pvf.Token{gateNum(103), gateNum(17), gateNum(1)}
	if ObjectiveSupported(d) {
		t.Fatal("unsupported proof")
	}
	d.ObjectiveCells = []pvf.Token{gateNum(107), gateNum(3), gateNum(0)}
	if ObjectiveSupported(d) {
		t.Fatal("empty threshold")
	}
}

func TestLegionQuestCN(t *testing.T) {
	root := os.Getenv("DNF_TEST_CATALOG_DIR")
	if root == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR")
	}
	qs, err := catalog.LoadQuests(filepath.Join(root, "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	src := qs.Source.Checksum
	g, err := catalog.LoadGameplay(filepath.Join(root, "gameplay.json"), src)
	if err != nil {
		t.Fatal(err)
	}
	starter, err := catalog.LoadStarter(filepath.Join(root, "starter.json"), src)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	s, db, _ := gateSession(t)
	s.Gameplay, s.Catalog, s.Starter = &g, &qs, &starter
	s.Role.Level = 115
	if _, _, err = db.AddExperience(ctx, s.Role.ID, "level", g.ExperienceForLevel(115), g.Level); err != nil {
		t.Fatal(err)
	}
	if err = db.MarkTutorialComplete(ctx, s.Role.ID, src); err != nil {
		t.Fatal(err)
	}
	request := func(id uint16, q uint16, success bool) {
		t.Helper()
		p := gatePacket(q)
		p[0] = byte(id)
		if id == 34 {
			p = append(p, 255, 255, 0, 0, 255, 255)
		}
		if _, err := s.Handle(id, p); (err == nil) != success {
			t.Fatalf("C%d quest %d expected success %t: %v", id, q, success, err)
		}
	}
	left := func(q uint16, n uint32) {
		t.Helper()
		rows, err := db.Quests(ctx, s.Role.ID, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.ID == q && row.Status == "accepted" && row.Remaining == n {
				return
			}
		}
		t.Fatalf("want %d remaining %d, have %v", q, n, rows)
	}
	clear := func(content uint16, difficulty byte, key string, expect bool) {
		t.Helper()
		if _, err := db.ChargeLegionEntry(ctx, s.Role.ID, key, 0, nil, characters.LegionAdmission{Content: content, Week: "test", Limit: 20}); err != nil {
			t.Fatal(err)
		}
		used, err := s.LegionCleared(content, difficulty, key)
		if err != nil || used != expect {
			t.Fatalf("unexpected clear %d/%d/%s changed=%v: %v", content, difficulty, key, used, err)
		}
	}
	// The older guide quests have story prerequisites. Satisfy these only
	// on the temporary role after verifying that acceptance is blocked.
	s.Role.Fame = 120760
	for _, tc := range []struct{ id, content uint16 }{{13714, 101}, {21093, 102}, {22480, 103}, {22763, 105}} {
		request(31, tc.id, false)
		def := qs.Quests[uint32(tc.id)]
		if len(def.Prerequisites) != 1 {
			t.Fatal("guide prerequisites changed", tc.id)
		}
		pre := uint16(def.Prerequisites[0])
		if err := db.AcceptQuest(ctx, s.Role.ID, pre, src, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := db.FinishQuest(ctx, s.Role.ID, pre, src, catalog.QuestReward{}, g.Level); err != nil {
			t.Fatal(err)
		}
		request(31, tc.id, true)
		left(tc.id, 1)
		clear(tc.content, 0, fmt.Sprintf("guide-%d", tc.id), true)
		left(tc.id, 0)
		request(33, tc.id, true)
		request(34, tc.id, true)
	}
	clear(107, 2, "before", false)
	for _, q := range []uint16{22932, 23128, 26584} {
		s.Role.Fame = 41928
		request(31, q, false)
		s.Role.Fame = 120760
		request(31, q, true)
		request(33, q, false)
		request(34, q, false)
	}
	request(32, 23128, false)
	request(32, 26584, false)
	left(22932, 1)
	left(23128, 1)
	left(26584, 5)
	clear(107, 2, "before", false)
	if _, err := s.LegionCleared(107, 2, "no-entry"); err == nil {
		t.Fatal("unpaid run accepted")
	}
	clear(106, 0, "venus", true)
	left(22932, 0)
	left(23128, 1)
	left(26584, 5)
	clear(107, 0, "normal", false)
	clear(107, 1, "expert", true)
	left(23128, 0)
	left(26584, 5)
	if _, err := s.LegionCleared(107, 2, "expert"); err == nil {
		t.Fatal("changed run difficulty")
	}
	for i := 1; i <= 5; i++ {
		key := fmt.Sprint("master-", i)
		clear(107, 2, key, true)
		clear(107, 2, key, false)
		left(26584, uint32(5-i))
		if i < 5 {
			out, err := s.Handle(31, gatePacket(26584))
			if err != nil || binary.LittleEndian.Uint32(out[0].Body[3:]) != uint32(5-i) {
				t.Fatal("retry reset objective", err)
			}
			request(33, 26584, false)
			request(34, 26584, false)
		}
	}
	for _, q := range []uint16{22932, 23128, 26584} {
		request(33, q, true)
		request(34, q, true)
		request(34, q, true)
	}
	items, err := db.Items(ctx, s.Role.ID)
	if err != nil {
		t.Fatal(err)
	}
	quantities := map[uint32]uint32{}
	for _, it := range items {
		quantities[it.Template] += it.Quantity
	}
	if quantities[10404330] != 100 || quantities[10421336] != 1 || quantities[490042117] != 1 {
		t.Fatal("incorrect rewards", quantities)
	}
}
