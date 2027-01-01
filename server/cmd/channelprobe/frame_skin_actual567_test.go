package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestFrameSkin567ActualSavedRoles(t *testing.T) {
	pvfPath, dbPath := os.Getenv("FRAME_SKIN_PVF_CACHE"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if pvfPath == "" || dbPath == "" {
		t.Skip("requires actual 567 PVF and checkpointed roles")
	}
	a, e := pvf.OpenScriptCache(pvfPath)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	catalog, e := catalog.NewPVFFrameSkinCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(dbPath)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "roles.sqlite")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	roles, e := store.List(t.Context())
	if e != nil || len(roles) != 71 {
		t.Fatal(len(roles), e)
	}
	checked := 0
	for _, role := range roles {
		state, e := store.FrameSkins567(t.Context(), role.ID, catalog.Defaults, catalog.RaidDefault, catalog.Family)
		if e != nil {
			t.Fatalf("role %d: %v", role.ID, e)
		}
		if _, e = gamewire.FrameSkinOwned567(state.Character, state.Account); e != nil {
			t.Fatalf("role %d ownership %v", role.ID, e)
		}
		if _, e = gamewire.FrameSkinSelected567(state.Selected, state.Raid); e != nil {
			t.Fatalf("role %d selection %v", role.ID, e)
		}
		if role.ID == 1 {
			if state.Selected != [3]uint32{420000040, 50000, 60000} {
				t.Fatalf("Demo selected frames not retained: %v", state.Selected)
			}
			t.Logf("Demo frames %v raid %v, character-owned %d account-owned %d", state.Selected, state.Raid, len(state.Character), len(state.Account))
		}
		checked++
	}
	if checked != 71 {
		t.Fatal(checked)
	}
}

// Actual stage57 requests: selecting a character-info or request frame
// sends that family FIRST rather than the canonical stored/N1546 order.
func TestFrameSkin567ClickedFamilyActual(t *testing.T) {
	path, db := os.Getenv("FRAME_SKIN_PVF_CACHE"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if path == "" || db == "" {
		t.Skip("real PVF and saved roles required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	cat, e := catalog.NewPVFFrameSkinCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name, raw string
		expected  [3]uint32
	}{
		{"seq63-personal", "00000000000000008674d21a28b1081950c300000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000", [3]uint32{420000040, 50000, 450000006}},
		{"seq67-personal", "00000000000000008374d21a28b1081950c300000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000", [3]uint32{420000040, 50000, 450000003}},
		{"seq76-request", "000000000000000003de391a28b1081960ea00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000", [3]uint32{420000040, 440000003, 60000}},
		{"seq78-party", "000000000000000036b1081950c3000060ea00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000", [3]uint32{420000054, 50000, 60000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := filepath.Join(t.TempDir(), "roles.sqlite")
			if e = os.WriteFile(copy, data, 0600); e != nil {
				t.Fatal(e)
			}
			s, e := characters.Open(copy)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			ctx := t.Context()
			b, e := hex.DecodeString(tc.raw)
			if e != nil || len(b) != 88 {
				t.Fatal(len(b), e)
			}
			kind, ids, e := gamewire.ParseFrameSkinSelection567(b)
			if e != nil {
				t.Fatal(e)
			}
			before, e := s.FrameSkins567(ctx, 1, cat.Defaults, cat.RaidDefault, cat.Family)
			if e != nil {
				t.Fatal(e)
			}
			state, e := s.SelectFrameSkins567(ctx, 1, cat.Defaults, cat.RaidDefault, cat.Family, kind, ids)
			if e != nil || state.Selected != tc.expected {
				t.Fatal(state, e)
			}
			active, e := gamewire.FrameSkinSelected567(state.Selected, state.Raid)
			if e != nil {
				t.Fatal(e)
			}
			for k, w := range tc.expected {
				if binary.LittleEndian.Uint32(active[1+4*k:]) != w {
					t.Fatal("selected wire family order", active)
				}
			}
			ack, e := gamewire.FrameSkinAck567(b)
			if e != nil || !bytes.Equal(ack[1:89], b) {
				t.Fatal("ack not echo", ack, e)
			}
			if !bytes.Equal(frameIDsForTest(before.Raid), frameIDsForTest(state.Raid)) {
				t.Fatal("raid selection changed")
			}
			if before2, e := s.FrameSkins567(ctx, 1, cat.Defaults, cat.RaidDefault, cat.Family); e != nil || before2.Selected != tc.expected {
				t.Fatal(before2, e)
			}
			wrong := ids
			wrong[1] = wrong[0]
			if _, e = s.SelectFrameSkins567(ctx, 1, cat.Defaults, cat.RaidDefault, cat.Family, kind, wrong); e == nil {
				t.Fatal("duplicate family accepted")
			}
			wrong = ids
			wrong[1] = 99999999
			if _, e = s.SelectFrameSkins567(ctx, 1, cat.Defaults, cat.RaidDefault, cat.Family, kind, wrong); e == nil {
				t.Fatal("foreign skin accepted")
			}
		})
	}
}
func frameIDsForTest(ids []uint32) []byte {
	var b []byte
	for _, v := range ids {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b
}
