package world

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestGuildHallCapturedEntry567(t *testing.T) {
	source, snapshot := os.Getenv("DNF_TEST_GUILD_WORLD"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if source == "" || snapshot == "" {
		t.Skip("real world and isolated character snapshot required")
	}
	town, err := catalog.LoadWorld(source)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "characters.sqlite")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := characters.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	roles, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	request, err := hex.DecodeString("0800000000000000cc012c010526000000010000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	verified := map[bool]bool{}
	for _, role := range roles {
		guild, err := store.GuildProfile(t.Context(), "local-stage1", role.ID)
		if err != nil {
			t.Fatal(err)
		}
		member := guild != nil
		if verified[member] {
			continue
		}
		start := characters.Position{Town: 38, Area: 1}
		s := Session{Catalog: &town, Store: store, Role: role, Position: start}
		packets, err := s.Handle(36, request)
		if member {
			if err != nil || len(packets) != 3 || s.Position.Town != 8 || s.Position.Area != 0 ||
				s.Position.X != 460 || s.Position.Y != 300 {
				t.Fatalf("guild member arrival: %+v, %v", s.Position, err)
			}
		} else if err == nil || s.Position != start {
			t.Fatalf("nonmember moved: %+v, %v", s.Position, err)
		}
		verified[member] = true
		if len(verified) == 2 {
			return
		}
	}
	t.Fatal("snapshot needs a guild member and a nonmember")
}

func TestGuildHallCapturedSeriaReturn567(t *testing.T) {
	source, snapshot := os.Getenv("DNF_TEST_GUILD_WORLD"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if source == "" || snapshot == "" {
		t.Skip("actual world/snapshot required")
	}
	town, e := catalog.LoadWorld(source)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(snapshot)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "characters.sqlite")
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	roles, e := store.List(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	var role characters.Role
	for _, v := range roles {
		if v.ID == 1 {
			role = v
			break
		}
	}
	if role.ID == 0 {
		t.Fatal("role absent")
	}
	req, e := hex.DecodeString("26000000010000002d02d2000508000000000000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	start := characters.Position{Town: 8, Area: 0, X: 643, Y: 454}
	s := Session{Catalog: &town, Store: store, Role: role, Position: start}
	packets, e := s.Handle(36, req)
	if e != nil || len(packets) != 3 || s.Position.Town != 38 || s.Position.Area != 1 || s.Position.X != 557 || s.Position.Y != 210 {
		t.Fatal(s.Position, e)
	}
	for _, mutate := range []func([]byte){func(b []byte) { b[13] = 9 }, func(b []byte) { binary.LittleEndian.PutUint16(b[8:], 65000) }, func(b []byte) { b[12] = 7 }} {
		bad := append([]byte(nil), req...)
		mutate(bad)
		s.Position = start
		if _, e = s.Handle(36, bad); e == nil || s.Position != start {
			t.Fatal("malformed return accepted", s.Position, e)
		}
	}
}

func TestGuildHallCapturedOutsideAndTownMenu567(t *testing.T) {
	source, snapshot := os.Getenv("DNF_TEST_GUILD_WORLD"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if source == "" || snapshot == "" {
		t.Skip("actual world/snapshot required")
	}
	town, e := catalog.LoadWorld(source)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(snapshot)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "characters.sqlite")
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	roles, e := store.List(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	var member, nonmember characters.Role
	for _, v := range roles {
		g, e := store.GuildProfile(t.Context(), "local-stage1", v.ID)
		if e != nil {
			t.Fatal(e)
		}
		if g != nil && v.ID == 1 {
			member = v
		} else if g == nil && nonmember.ID == 0 {
			nonmember = v
		}
	}
	if member.ID == 0 || nonmember.ID == 0 {
		t.Fatal("fixture guild membership missing")
	}
	entry, e := hex.DecodeString("0800000000000000cc012c0105f1000000010000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	outside, e := hex.DecodeString("26000000010000002d02d2000508000000010000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	start := characters.Position{Town: 241, Area: 1, X: 262, Y: 344}
	s := Session{Catalog: &town, Store: store, Role: member, Position: start}
	if packets, e := s.Handle(36, entry); e != nil || len(packets) != 3 || s.Position.Town != 8 || s.Position.Area != 0 || s.Position.X != 460 || s.Position.Y != 300 {
		t.Fatal("actual outside Seria guild entry", s.Position, e)
	}
	s.Role, s.Position = nonmember, start
	if _, e = s.Handle(36, entry); e == nil || s.Position != start {
		t.Fatal("nonmember menu bypass")
	}
	s.Role, s.Position = member, characters.Position{Town: 8, Area: 1, X: 687, Y: 131}
	if packets, e := s.Handle(36, outside); e != nil || len(packets) != 3 || s.Position.Town != 38 || s.Position.Area != 1 || s.Position.X != 557 || s.Position.Y != 210 {
		t.Fatal("actual guild outside return", s.Position, e)
	}
	bad := append([]byte(nil), entry...)
	bad[8] = 0
	bad[9] = 0
	s.Position = start
	if _, e = s.Handle(36, bad); e == nil || s.Position != start {
		t.Fatal("invalid landing accepted")
	}
}
