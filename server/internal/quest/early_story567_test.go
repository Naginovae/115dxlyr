package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestEarlyStoryActualChain567(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires actual CN catalog")
	}
	dir := filepath.Dir(path)
	ctx := context.Background()
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	hash := q.Source.Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), hash)
	if err != nil {
		t.Fatal(err)
	}
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), hash)
	if err != nil {
		t.Fatal(err)
	}
	w, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := catalog.LoadDungeons(filepath.Join(dir, "quest-dungeons.json"), hash)
	if err != nil {
		t.Fatal(err)
	}
	st, err := characters.Open(filepath.Join(t.TempDir(), "story.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, open := range []func(context.Context) error{st.OpenGameplay, st.OpenQuests, st.OpenWorld} {
		if err = open(ctx); err != nil {
			t.Fatal(err)
		}
	}
	options := make([]byte, 12)
	options[4] = 255
	options[6] = 1
	role, err := st.Create(ctx, "StoryTest", 0, options)
	if err != nil {
		t.Fatal(err)
	}
	if err = st.MarkTutorialComplete(ctx, role.ID, hash); err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.AddExperience(ctx, role.ID, "tutorial", g.ExperienceForLevel(2), g.Level); err != nil {
		t.Fatal(err)
	}
	role.Level = 2
	town := &world.Session{Catalog: &w, Store: st, Role: role, Position: characters.Position{Town: 38, Area: 0, X: 1227, Y: 164}}
	s := Session{EarlyStory567: true, Dungeons: &d, Catalog: &q, Gameplay: &g, Starter: &starter, Store: st, Role: role, World: town}
	for _, id := range []uint16{3145, 4873, 3146, 3147, 3148, 3149, 3150, 3151, 3154, 3155, 3156, 3160, 3168, 21094, 3169, 3170, 3171, 3172, 3173, 3175, 3176, 3178, 3179, 3180, 3181, 21027, 21028, 3184, 3185, 3189, 3190, 3191, 3192} {
		def := q.Quests[uint32(id)]
		accept := binary.LittleEndian.AppendUint16([]byte{31, 0}, id)
		if _, err = s.Handle(31, accept); err != nil {
			t.Fatalf("accept %d level %d: %v", id, s.Role.Level, err)
		}
		finish := append(binary.LittleEndian.AppendUint16([]byte{34, 0}, id), 255, 255, 1, 0, 255, 255)
		if def.Kind == "[clear map]" {
			if _, err = s.Handle(34, finish); err == nil {
				t.Fatalf("completed %d without source clear", id)
			}
			maze, e := s.NextClearMapDungeon(0)
			if e != nil || maze.QuestID != id {
				t.Fatalf("actual maze %d %v %v", id, maze.QuestID, e)
			}
			if e = s.ClearMap(uint32(def.ObjectiveCells[0].Value)); e != nil {
				t.Fatal(e)
			}
		} else if def.Kind == "[reach the range]" {
			c := def.ObjectiveCells
			town.Position = characters.Position{Town: uint32(c[0].Value), Area: uint32(c[1].Value), X: uint16(c[2].Value - 1), Y: uint16(c[3].Value)}
			if err = s.SettlePosition(); err != nil {
				t.Fatal(err)
			}
			if _, err = s.Handle(34, finish); err == nil {
				t.Fatalf("completed range %d before valid placement", id)
			}
			if id == 3156 {
				move := make([]byte, 32)
				binary.LittleEndian.PutUint32(move, 39)
				binary.LittleEndian.PutUint16(move[8:], 300)
				binary.LittleEndian.PutUint16(move[10:], 200)
				binary.LittleEndian.PutUint32(move[13:], 38)
				binary.LittleEndian.PutUint16(move[17:], 3)
				if _, e := town.Handle(36, move); e == nil {
					t.Fatal("Hendon gate bypassed unfinished 3156")
				}
			}
			progress := make([]byte, 16)
			binary.LittleEndian.PutUint16(progress, 33)
			binary.LittleEndian.PutUint16(progress[2:], id)
			if pk, e := s.Handle(33, progress); e != nil || len(pk) != 0 {
				t.Fatalf("early callback should defer %d %v %v", id, pk, e)
			}
			town.Position.X = uint16(c[2].Value)
			if err = s.SettlePosition(); err != nil {
				t.Fatal(err)
			}
			pk, e := s.ResumeEarlyStoryRanges567()
			if e != nil || len(pk) == 0 || len(pk[0].Body) != 16 {
				t.Fatalf("range %d missing confirmation %v %v", id, pk, e)
			}
		} else if def.Kind == "[meet npc]" || def.Kind == "[seek n meet npc]" {
			npc := uint32(def.ObjectiveCells[len(def.ObjectiveCells)-1].Value)
			found := false
			for _, a := range w.Areas {
				town.Position = characters.Position{Town: a.Town, Area: a.Area}
				if s.HasNPC(npc) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("missing source NPC %d for quest %d", npc, id)
			}
			if err = s.SettlePosition(); err != nil {
				t.Fatal(err)
			}
		}
		before, _ := st.TotalExperience(ctx, role.ID)
		pk, e := s.Handle(34, finish)
		if e != nil {
			t.Fatalf("finish %d: %v", id, e)
		}
		after, _ := st.TotalExperience(ctx, role.ID)
		var completion, available, placement int = -1, -1, -1
		for i, p := range pk {
			if p.Kind == 1 && p.ID == 34 {
				completion = i
				want := byte(3)
				if id == 4873 {
					want = 4
				}
				if len(p.Body) < 16 || p.Body[3] != want {
					t.Fatalf("bad CN completion %d %x", id, p.Body)
				}
			}
			if p.Kind == 0 && p.ID == 21 {
				available = i
			}
			if p.Kind == 0 && p.ID == 23 {
				placement = i
			}
		}
		if completion < 0 {
			t.Fatalf("missing finish %d", id)
		}
		if def.Kind == "[clear map]" && id != 3169 && available >= completion {
			t.Fatalf("successor list after clear-map completion %d: %d,%d", id, available, completion)
		}
		if id == 3156 && placement < 0 {
			t.Fatal("Henton gate missing refresh")
		}
		if id == 3156 {
			move := make([]byte, 32)
			binary.LittleEndian.PutUint32(move, 39)
			binary.LittleEndian.PutUint16(move[8:], 300)
			binary.LittleEndian.PutUint16(move[10:], 200)
			binary.LittleEndian.PutUint32(move[13:], 38)
			binary.LittleEndian.PutUint16(move[17:], 3)
			if pk, e := town.Handle(36, move); e != nil || len(pk) < 3 {
				t.Fatal("completed gate did not open", pk, e)
			}
		}
		if _, e = s.Handle(34, finish); e != nil {
			t.Fatal("replay", id, e)
		}
		replayXP, _ := st.TotalExperience(ctx, role.ID)
		if replayXP != after {
			t.Fatalf("replay credited %d", id)
		}
		t.Logf("quest %d: XP %d -> %d level %d", id, before, after, s.Role.Level)
	}
	if s.Role.Level < 22 {
		t.Fatal("skycastle chain stalled")
	}
	// Reproduce a pre-update stuck save independently: completed first task,
	// experience still below the next real minimum, no active epic.
	old, err := st.Create(ctx, "StuckStory", 0, options)
	if err != nil {
		t.Fatal(err)
	}
	old.Level = 2
	if err = st.MarkTutorialComplete(ctx, old.ID, hash); err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.AddExperience(ctx, old.ID, "fixture-stuck", g.ExperienceForLevel(2), g.Level); err != nil {
		t.Fatal(err)
	}
	if err = st.AcceptQuest(ctx, old.ID, 3145, hash, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = st.FinishQuest(ctx, old.ID, 3145, hash, catalog.QuestReward{}, g.Level); err != nil {
		t.Fatal(err)
	}
	fixed, changed, err := RepairEarlyStory567(ctx, st, old, &q, &starter, &g)
	if err != nil || !changed || fixed.Level != 5 {
		t.Fatal(fixed, changed, err)
	}
	_, changed, err = RepairEarlyStory567(ctx, st, fixed, &q, &starter, &g)
	if err != nil || changed {
		t.Fatal("repeated repair", changed, err)
	}
	states, err := st.Quests(ctx, old.ID, hash)
	if err != nil || len(states) != 1 || states[0].ID != 3145 || states[0].Status != "completed" {
		t.Fatal(fmt.Sprintf("repair changed quest state: %v %v", states, err))
	}
}
