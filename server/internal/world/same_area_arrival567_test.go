package world

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestSameAreaArrival567ActualQuest(t *testing.T) {
	d := os.Getenv("DNF_TEST_CATALOG_DIR")
	if d == "" {
		t.Skip("actual current world catalog required")
	}
	w, e := catalog.LoadWorld(filepath.Join(d, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	p, e := hex.DecodeString("2800000000000000c406cb000028000000000000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	origin := characters.Position{Town: 40, Area: 0, X: 1600, Y: 203}
	s := Session{Catalog: &w, Transient: true, Role: characters.Role{ID: 1, Level: 115}, Position: origin}
	out, e := s.Handle(36, p)
	if e != nil || len(out) != 3 || out[0].ID != 36 || s.Position.X != 1732 || s.Position.Y != 203 {
		t.Fatal(s.Position, out, e)
	}
	s.Position = origin
	invalid := append([]byte(nil), p...)
	binary.LittleEndian.PutUint16(invalid[8:], 65535)
	if _, e = s.Handle(36, invalid); e == nil || s.Position != origin {
		t.Fatal("invalid bounds accepted")
	}
	invalid = append([]byte(nil), p...)
	binary.LittleEndian.PutUint32(invalid, 50)
	if _, e = s.Handle(36, invalid); e == nil || s.Position != origin {
		t.Fatal("cross-town nonportal accepted")
	}
	invalid = append([]byte(nil), p...)
	binary.LittleEndian.PutUint32(invalid[13:], 39)
	if _, e = s.Handle(36, invalid); e == nil || s.Position != origin {
		t.Fatal("stale origin accepted")
	}
	s.Role.Level = 14
	if _, e = s.Handle(36, p); e == nil || s.Position != origin {
		t.Fatal("minimum level bypassed")
	}
	t.Log("stage51 C36 exact packet -> current PVF West Coast walkable [18,177,2420,300]; no portal bypass")
}
