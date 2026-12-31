package world

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestTeleport567SeriaObservedGates(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires staged CN world")
	}
	wc, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	origin := characters.Position{Town: 38, Area: 1, X: 561, Y: 234}
	samples := []struct {
		msg        string
		town, area uint32
		minimum    byte
	}{
		{"8f00000001000000fc0277000526000000010000000000000500000000000000", 143, 1, 100},
		{"8f00000001000000d00278000526000000010000000000000500000000000000", 143, 1, 100},
		{"3f00000000000000dd03fc000526000000010000000000000500000000000000", 63, 0, 87},
	}
	for _, sample := range samples {
		request, err := hex.DecodeString(sample.msg)
		if err != nil {
			t.Fatal(err)
		}
		s := Session{Catalog: &wc, Transient: true, Role: characters.Role{ID: 4, Level: sample.minimum - 1}, Position: origin}
		if _, err = s.Handle(36, request); err == nil || s.Position != origin {
			t.Fatal("minimum level bypassed", s.Position)
		}
		s.Role.Level = 115
		packets, err := s.Handle(36, request)
		if err != nil || len(packets) != 3 || s.Position.Town != sample.town || s.Position.Area != sample.area {
			t.Fatalf("request %s: %v %v", sample.msg, s.Position, err)
		}
		if sample.town == 63 {
			if s.Position.X != 926 || s.Position.Y != 252 || s.Validate(s.Position) != nil {
				t.Fatal("invalid stadium placement", s.Position)
			}
			s.Position = origin
			request[8], request[9] = 0xff, 0xff
			if _, err = s.Handle(36, request); err == nil || s.Position != origin {
				t.Fatal("unbounded correction", s.Position)
			}
		}
	}
	s := Session{Catalog: &wc, Transient: true, Role: characters.Role{ID: 4, Level: 85, Mode: characters.CharacterModeOdyssey}}
	point := characters.Position{Town: 166, Area: 1, X: 500, Y: 160}
	if err = s.Validate(point); err != nil {
		t.Fatal(err)
	}
	s.Role.Mode = characters.CharacterModeOrdinary
	if s.Validate(point) == nil {
		t.Fatal("ordinary character used Odyssey threshold")
	}
	s.Role.Level = 115
	for k, a := range wc.Areas {
		for _, p := range a.Pending {
			if p != "unsupported permission [level acc enter force level]" {
				continue
			}
			if _, err := a.EntryQuest(wc.Source.Format); err != nil {
				t.Fatalf("%s %v", k, err)
			}
			a.Definition = nil
			if _, err := a.EntryQuest(wc.Source.Format); err == nil {
				t.Fatalf("%s unverified range", k)
			}
		}
	}
}
