package catalog_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

func TestAscensionScene567(t *testing.T) {
	if d, err := catalog.LoadAscensionScene567(nil); err == nil || d != nil {
		t.Fatal("accepted missing archive")
	}
	path := os.Getenv("DNF_TEST_567_CACHE")
	if path == "" {
		path = filepath.Join("..", "..", "catalogs", "cn-permanent", "events-56715.db")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Skip("requires 56.7.15 CN event cache")
		}
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	d, err := catalog.LoadAscensionScene567(a)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != 400002429 || d.QuestID != 26606 || d.ClearMap != 400008227 ||
		!d.NoFatigue || !d.NoExperience || !d.ExcludeGoldDrop || len(d.EntryCosts) != 0 ||
		d.EntryFatigue != 0 || d.MinimumFatigue != 0 || len(d.Rooms) != 1 {
		t.Fatal("incorrect admission, layout or reward profile")
	}
	s, err := tutorial.NewQuestDungeon(*d, 2)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 32)
	binary.LittleEndian.PutUint32(b, d.ID)
	b[9], b[10] = 255, 255
	if _, err := s.Handle(16, b); err == nil || s.Active {
		t.Fatal("accepted ordinary dungeon selection")
	}
	binary.LittleEndian.PutUint32(b[16:], 26606)
	packets, err := s.Handle(16, b)
	if err != nil || len(packets) != 3 || packets[0].ID != 16 || packets[1].ID != 28 || packets[2].ID != 29 {
		t.Fatal("expected selection, dungeon and start map without fatigue", err)
	}
	change := make([]byte, 128)
	change[10], change[104] = 1, 4
	body := packets[2].Body
	for i, actors := range [][]uint32{
		{407006115, 407006116},
		{407006116, 407006115},
		{75099, 407006207, 407006207, 407006212, 407006212, 407006208, 407006209, 407006210, 407006211},
	} {
		if i > 0 {
			ps, err := s.Handle(45, change)
			if err != nil || len(ps) != 2 || ps[0].ID != 45 || ps[1].ID != 29 {
				t.Fatalf("layer %d transition: %v", i, err)
			}
			body = ps[1].Body
		}
		if s.Room.ID != uint32(400008225+i) || len(s.Room.Monsters) != len(actors) || len(s.Room.Source.SHA256) != 64 || s.Completed {
			t.Fatalf("unexpected layer %d", i)
		}
		if len(body) < 37 || body[2] != [3]byte{0, 1, 1}[i] || body[31] != [3]byte{1, 1, 2}[i] ||
			binary.LittleEndian.Uint32(body[32:]) != s.Room.ID || int(body[36]) != len(actors) {
			t.Fatalf("incorrect scene operation, map or actor count in N29 for layer %d", i)
		}
		for j, m := range s.Room.Monsters {
			dummy := i == 2 && j == 0
			if m.Template != actors[j] || m.Row != uint32(j) || m.Level != 110 || (m.Rank == 3) != dummy || (m.Team == 100) != dummy {
				t.Fatalf("layer %d row %d: %+v", i, j, m)
			}
		}
		if _, err := s.Handle(37, make([]byte, 16)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Handle(45, change); err == nil || s.Room.ID != 400008227 || s.Completed {
		t.Fatal("unexpected layer after cinematic")
	}
}
