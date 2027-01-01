package world

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNightmareArrivalStage60Actual(t *testing.T) {
	d := os.Getenv("DNF_TEST_CATALOG_DIR")
	if d == "" {
		t.Skip("current world catalog required")
	}
	w, e := catalog.LoadWorld(filepath.Join(d, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	p, e := hex.DecodeString("dd000000010000005802fa0005dd000000010000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	origin := characters.Position{Town: 221, Area: 1, X: 600, Y: 264}
	s := Session{Catalog: &w, Transient: true, Role: characters.Role{ID: 1, Level: 115}, Position: origin}
	if _, e = s.Handle(36, p); e == nil {
		t.Fatal("unarmed exact request accepted")
	}
	s.ArmNightmareArrival567(1)
	out, e := s.Handle(36, p)
	if e != nil || len(out) != 3 || out[0].ID != 36 || s.Position.Y != 264 {
		t.Fatal("real stage60 C36", s.Position, out, e)
	}
	if _, e = s.Handle(36, p); e == nil {
		t.Fatal("duplicate accepted")
	}
	for _, kind := range []string{"cross", "stale", "bounds", "owner", "expired"} {
		s.Position = origin
		s.ArmNightmareArrival567(1)
		invalid := append([]byte(nil), p...)
		switch kind {
		case "cross":
			binary.LittleEndian.PutUint32(invalid[4:], 2)
		case "stale":
			binary.LittleEndian.PutUint32(invalid[13:], 222)
		case "bounds":
			binary.LittleEndian.PutUint16(invalid[8:], 65535)
		case "owner":
			s.Role.ID = 2
		case "expired":
			s.nightmareArrival.until = time.Now().Add(-time.Second)
		}
		if _, e = s.Handle(36, invalid); e == nil {
			t.Fatal("invalid accepted", kind)
		}
		if s.Position != origin {
			t.Fatal("invalid moved", kind)
		}
		s.Role.ID = 1
		if _, e = s.Handle(36, p); e == nil {
			t.Fatal("invalid preserved lease", kind)
		}
	}
}
