package quest

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/world"
)

func TestEquipmentSlotQuestsCN(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to the CN catalogue")
	}
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	source := qc.Source.Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	if err != nil {
		t.Fatal(err)
	}
	gp, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	if err != nil {
		t.Fatal(err)
	}
	wc, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	slots := []struct {
		open, follow, slot uint16
		level, flag        byte
		cost, item         uint32
	}{
		{649, 676, 22, 60, 0x01, 100, 100341663},
		{650, 677, 23, 65, 0x02, 200, 100350730},
		{2636, 2711, 25, 90, 0x10, 300, 100390006},
	}
	for _, where := range []struct {
		town, area uint32
		alternate  bool
	}{
		{38, 1, false}, // [complete npc index] -1 permits town dialogue.
		{40, 2, false}, // Iris, NPC 28.
		{139, 0, true}, // After quest 13434, NPC 100001447.
		{139, 1, true},
	} {
		t.Run(fmt.Sprintf("town%d_area%d", where.town, where.area), func(t *testing.T) {
			ctx := t.Context()
			s, store, _ := gateSession(t)
			role := s.Role.ID
			s.Catalog, s.Starter, s.Gameplay = &qc, &starter, &gp
			if err := store.MarkTutorialComplete(ctx, role, source); err != nil {
				t.Fatal(err)
			}
			if _, _, err := store.AddExperience(ctx, role, "slot-test", gp.ExperienceForLevel(115), gp.Level); err != nil {
				t.Fatal(err)
			}
			s.Role.Level = 115
			s.World = &world.Session{Store: store, Role: s.Role, Catalog: &wc, Position: characters.Position{Town: where.town, Area: where.area}}
			if where.alternate {
				if err := store.AcceptQuest(ctx, role, 13434, source, 0); err != nil {
					t.Fatal(err)
				}
				if _, err := store.FinishQuest(ctx, role, 13434, source, catalog.QuestReward{}, gp.Level); err != nil {
					t.Fatal(err)
				}
			}
			handle := func(cmd, id uint16, wantOK bool) []Packet {
				t.Helper()
				p := make([]byte, 16)
				binary.LittleEndian.PutUint16(p, cmd)
				binary.LittleEndian.PutUint16(p[2:], id)
				switch cmd {
				case 33:
					p[4] = 0x10
				case 34:
					copy(p[4:], []byte{255, 255, 1, 0, 255, 255})
				}
				out, err := s.Handle(cmd, p)
				if (err == nil) != wantOK {
					t.Fatalf("quest %d C%d expected success=%v: %v", id, cmd, wantOK, err)
				}
				if wantOK && !slices.ContainsFunc(out, func(p Packet) bool {
					return p.ID == cmd && p.Kind == 1 && len(p.Body) >= 3 && p.Body[0] == 1 && binary.LittleEndian.Uint16(p.Body[1:]) == id
				}) {
					t.Fatalf("quest %d missing S%d success", id, cmd)
				}
				if cmd == 34 && wantOK {
					for _, p := range out {
						if p.Kind != 1 || p.ID != 34 {
							continue
						}
						n := 0
						for _, step := range slots {
							if id == step.follow {
								n = 1
							}
						}
						if len(p.Body) != (15+19*n+7)/8*8 || p.Body[3] != 3 || int(p.Body[9]) != n {
							t.Fatalf("quest %d bad completion %x", id, p.Body)
						}
					}
				}
				return out
			}
			flags := func(want byte) {
				t.Helper()
				got, err := store.EquipmentSlotFlags(ctx, role)
				if err != nil || got != want {
					t.Fatalf("stored slot flags %#x, expected %#x: %v", got, want, err)
				}
				for _, slot := range slots {
					if characters.EquipmentSlotUnlocked(got, slot.slot) != (want&slot.flag != 0) {
						t.Fatalf("body slot %d does not match mask %#x", slot.slot, want)
					}
				}
			}
			progress := func(id uint16, status string, remaining uint32) {
				t.Helper()
				all, err := store.Quests(ctx, role, source)
				if err != nil || !slices.Contains(all, characters.QuestState{ID: id, Status: status, Remaining: remaining}) {
					t.Fatalf("quest %d expected %s/%d, got %v: %v", id, status, remaining, all, err)
				}
			}
			items := func() map[uint32]uint32 {
				t.Helper()
				bag, err := store.Items(ctx, role)
				if err != nil {
					t.Fatal(err)
				}
				count := map[uint32]uint32{}
				for _, it := range bag {
					if it.Space == 0 {
						count[it.Template] += max(1, it.Quantity)
					}
				}
				return count
			}
			var mask byte
			var spare uint32
			flags(mask)
			for _, step := range slots {
				s.Role.Level = step.level - 1
				handle(31, step.open, false)
				s.Role.Level = 115
				s.InDungeon = true
				handle(31, step.open, false)
				s.InDungeon = false
				handle(31, step.follow, false)
				handle(31, step.open, true)
				handle(33, step.open, true)
				progress(step.open, "accepted", 0)
				flags(mask)
				reply := handle(34, step.open, true)
				if !slices.ContainsFunc(reply, func(p Packet) bool { return p.Name == "equipment_slot_unlocked" }) {
					t.Fatalf("quest %d did not notify the client of the slot unlock", step.open)
				}
				mask |= step.flag
				flags(mask)
				progress(step.open, "completed", 0)
				handle(34, step.open, true)
				flags(mask)
				handle(31, step.follow, true)
				handle(34, step.follow, false)
				if items()[step.item] != 0 {
					t.Fatalf("quest %d granted a free item", step.follow)
				}
				// Keep a surplus to catch accidental deletion of the entire
				// stack, and re-check that a receipt replay preserves it.
				if _, err := store.GrantBagItem(ctx, role, fmt.Sprintf("cubes-%d", step.follow), 3037, step.cost+1, 0, "[material]"); err != nil {
					t.Fatal(err)
				}
				spare++
				if err := s.SettlePosition(); err != nil {
					t.Fatal(err)
				}
				progress(step.follow, "accepted", 0)
				handle(33, step.follow, true)
				for range 2 {
					handle(34, step.follow, true)
					bag := items()
					if bag[3037] != spare || bag[step.item] != 1 {
						t.Fatalf("quest %d must cost %d cubes once and award item %d once, got %v", step.follow, step.cost, step.item, bag)
					}
					flags(mask)
				}
				progress(step.follow, "completed", 0)
			}
		})
	}
}
