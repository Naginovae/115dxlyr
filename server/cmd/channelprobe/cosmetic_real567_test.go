package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyCosmeticRealSave567(t *testing.T) {
	src, cache := os.Getenv("DNF_TEST_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if src == "" || cache == "" {
		t.Skip("requires caller-supplied rollback and PVF")
	}
	raw, e := os.ReadFile(src)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	prev := itemByTemplate
	itemByTemplate = gear.Item
	defer func() { itemByTemplate = prev }()
	roles, e := s.List(ctx)
	if e != nil {
		t.Fatal(e)
	}
	var names, effects, tags int
	for _, r := range roles {
		name, e := s.ExplorerName567(ctx, r.ID)
		if e != nil {
			t.Fatal(e)
		}
		if len(name) > 0 {
			names++
		}
		if _, known, e := s.CharacterDisplayEffect567(ctx, r.ID); e != nil {
			t.Fatal(e)
		} else if known {
			effects++
		}
		items, e := s.Items(ctx, r.ID)
		if e != nil {
			t.Fatal(e)
		}
		body, e := gamewire.UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, validatedMigratedLooks(items))
		if e != nil {
			t.Fatal(e)
		}
		if len(name) > 0 {
			if _, e = gamewire.WithExplorerName567(body, name); e != nil {
				t.Fatal("invalid persisted GBK", r.ID, e)
			}
		}
		for _, i := range items {
			if i.Space != 3 || i.Slot != 30 {
				continue
			}
			def, ok := gear.Item(i.Template)
			if !ok || def.Kind != "[name tag]" {
				t.Fatal("not a real owned name decoration")
			}
			tags++
			off := 195 + int(binary.LittleEndian.Uint32(body[185:189]))
			tail := body[off+1+35*int(body[off]):]
			// Expired records may display zero until existing permanent-item
			// policy renews the wire deadline, but never change raw state.
			if got := binary.LittleEndian.Uint32(tail[9:13]); got != 0 && got != i.Template {
				t.Fatal("name decoration visual identity changed")
			}
		}
	}
	t.Logf("roles=%d explorer-name=%d persisted-character-effect=%d equipped-name-tag=%d", len(roles), names, effects, tags)
	if names != len(roles) || effects == 0 || tags == 0 {
		t.Fatal("legacy cosmetic fixture incomplete")
	}
}
